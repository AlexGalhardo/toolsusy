package apiclientlab

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func startTestWSServer(t *testing.T, tlsMode bool) *httptest.Server {
	t.Helper()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		if key == "" {
			http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
			return
		}

		subproto := ""
		if protoHdr := r.Header.Get("Sec-WebSocket-Protocol"); protoHdr != "" {
			first, _, _ := strings.Cut(protoHdr, ",")
			subproto = strings.TrimSpace(first)
		}

		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "hijack unsupported", http.StatusInternalServerError)
			return
		}

		conn, rw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()

		resp := "HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + rfc6455AcceptKey(key) + "\r\n"
		if subproto != "" {
			resp += "Sec-WebSocket-Protocol: " + subproto + "\r\n"
		}
		resp += "\r\n"

		if _, err := rw.WriteString(resp); err != nil {
			return
		}

		if err := rw.Flush(); err != nil {
			return
		}

		for {
			opcode, payload, err := readServerWSFrame(rw.Reader)
			if err != nil {
				return
			}

			switch opcode {
			case wsOpText:
				txt := string(payload)
				switch txt {
				case "send-fragmented":
					// Send fragmented text with interleaved server Ping.
					_ = writeServerWSFrame(rw.Writer, false, wsOpText, []byte("part-1-"))
					_ = writeServerWSFrame(rw.Writer, true, wsOpPing, []byte("srv-ping"))
					_ = writeServerWSFrame(rw.Writer, true, wsOpContinuation, []byte("part-2"))
					_ = rw.Flush()
				case "server-close":
					_ = writeServerWSFrame(rw.Writer, true, wsOpClose, encodeClosePayload(WSCloseGoingAway, "bye"))
					_ = rw.Flush()
					return
				default:
					_ = writeServerWSFrame(rw.Writer, true, wsOpText, []byte("echo:"+txt))
					_ = rw.Flush()
				}
			case wsOpBinary:
				_ = writeServerWSFrame(rw.Writer, true, wsOpBinary, payload)
				_ = rw.Flush()
			case wsOpPing:
				_ = writeServerWSFrame(rw.Writer, true, wsOpPong, payload)
				_ = rw.Flush()
			case wsOpPong:
				// Ignore client pong in echo loop.
			case wsOpClose:
				_ = writeServerWSFrame(rw.Writer, true, wsOpClose, payload)
				_ = rw.Flush()
				return
			}
		}
	})

	if tlsMode {
		return httptest.NewTLSServer(handler)
	}

	return httptest.NewServer(handler)
}

func readServerWSFrame(r *bufio.Reader) (byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}

	opcode := hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	length := uint64(hdr[1] & 0x7F)

	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}

		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}

		length = binary.BigEndian.Uint64(ext[:])
	}

	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}

	payload := make([]byte, int(length))
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}

	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}

	return opcode, payload, nil
}

func writeServerWSFrame(w *bufio.Writer, fin bool, opcode byte, payload []byte) error {
	b0 := opcode & 0x0F
	if fin {
		b0 |= 0x80
	}

	hdr := []byte{b0}
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n <= 0xFFFF:
		hdr = append(hdr, 126)
		hdr = binary.BigEndian.AppendUint16(hdr, uint16(n))
	default:
		hdr = append(hdr, 127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}

	if _, err := w.Write(hdr); err != nil {
		return err
	}

	if n > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}

	return nil
}

func TestWSClientEchoFragmentedPingPongCloseAndRace(t *testing.T) {
	t.Parallel()

	srv := startTestWSServer(t, false)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	gotCh := make(chan WSMessage, 64)
	client, err := DialWS(t.Context(), Request{
		Protocol:     ProtocolWebSocket,
		URL:          wsURL,
		Subprotocols: []string{"chat.v1", "chat.v2"},
		Headers:      []KeyValue{{Key: "X-Client", Value: "toolsusy", Enabled: true}},
		Auth:         AuthConfig{Type: AuthBearer, Token: "ws-secret"},
	}, WSOptions{
		MaxBuffer: 20,
		OnMessage: func(m WSMessage) {
			select {
			case gotCh <- m:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("DialWS failed: %v", err)
	}

	if client.Subprotocol() != "chat.v1" {
		t.Fatalf("Subprotocol() = %q, want chat.v1", client.Subprotocol())
	}

	waitFor := func(pred func(WSMessage) bool) WSMessage {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case msg := <-gotCh:
				if pred(msg) {
					return msg
				}
			case <-deadline:
				t.Fatalf("timed out waiting for WebSocket message; logged=%+v", client.Messages())
			}
		}
	}

	// Text echo (including > 125 bytes to exercise 16-bit extended length).
	bigText := strings.Repeat("hello-", 40)
	if err := client.SendText(t.Context(), bigText); err != nil {
		t.Fatalf("SendText failed: %v", err)
	}

	echoed := waitFor(func(m WSMessage) bool {
		return m.Direction == WSDirectionIn && m.Type == WSMessageText && m.Text == "echo:"+bigText
	})
	if echoed.Text != "echo:"+bigText {
		t.Fatalf("unexpected echo: %q", echoed.Text)
	}

	// Binary echo.
	binPayload := []byte{0x00, 0x01, 0xFE, 0xFF}
	if err := client.SendBinary(t.Context(), binPayload); err != nil {
		t.Fatalf("SendBinary failed: %v", err)
	}

	waitFor(func(m WSMessage) bool {
		return m.Direction == WSDirectionIn && m.Type == WSMessageBinary && len(m.Data) == 4 && m.Data[3] == 0xFF
	})

	// Client ping -> server pong.
	if err := client.Ping(t.Context(), []byte("p1")); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	waitFor(func(m WSMessage) bool {
		return m.Direction == WSDirectionIn && m.Type == WSMessagePong && m.Text == "p1"
	})

	// Fragmented server text with interleaved server ping (auto-ponged by client).
	if err := client.SendText(t.Context(), "send-fragmented"); err != nil {
		t.Fatalf("SendText fragmented trigger failed: %v", err)
	}

	waitFor(func(m WSMessage) bool {
		return m.Direction == WSDirectionIn && m.Type == WSMessageText && m.Text == "part-1-part-2"
	})

	// Concurrent sends under -race.
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			_ = client.SendText(t.Context(), "concurrent")
			_ = client.Messages()
		})
	}
	wg.Wait()

	// Graceful close.
	if err := client.Close(WSCloseNormalClosure, "client done"); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	<-client.Done()

	if err := client.SendText(t.Context(), "after-close"); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed after close, got %v", err)
	}
}

func TestWSServerInitiatedCloseAndTLS(t *testing.T) {
	t.Parallel()

	tlsSrv := startTestWSServer(t, true)
	defer tlsSrv.Close()

	wssURL := "wss" + strings.TrimPrefix(tlsSrv.URL, "https")

	// DisallowInsecureTLS policy blocks wss with TLSInsecure.
	if _, err := DialWS(t.Context(), Request{
		URL:         wssURL,
		TLSInsecure: true,
	}, WSOptions{Limits: Limits{DisallowInsecureTLS: true}}); !errors.Is(err, ErrInsecureTLSDisallowed) {
		t.Fatalf("expected ErrInsecureTLSDisallowed, got %v", err)
	}

	// Connect via wss:// with TLSInsecure: true.
	client, err := DialWS(t.Context(), Request{
		URL:         wssURL,
		TLSInsecure: true,
	}, WSOptions{})
	if err != nil {
		t.Fatalf("DialWS wss failed: %v", err)
	}

	if err := client.SendText(t.Context(), "server-close"); err != nil {
		t.Fatalf("SendText server-close failed: %v", err)
	}

	select {
	case <-client.Done():
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for server close")
	}

	code, reason, closeErr := client.CloseInfo()
	if code != WSCloseGoingAway || reason != "bye" || closeErr != nil {
		t.Fatalf("CloseInfo() = (%d, %q, %v), want (%d, %q, nil)", code, reason, closeErr, WSCloseGoingAway, "bye")
	}
}
