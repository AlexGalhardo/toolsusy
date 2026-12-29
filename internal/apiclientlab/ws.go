package apiclientlab

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// RFC 6455 WebSocket opcodes and standard close status codes.
const (
	wsOpContinuation byte = 0x0
	wsOpText         byte = 0x1
	wsOpBinary       byte = 0x2
	wsOpClose        byte = 0x8
	wsOpPing         byte = 0x9
	wsOpPong         byte = 0xA

	// WSCloseNormalClosure indicates a normal WebSocket closure (1000).
	WSCloseNormalClosure = 1000
	// WSCloseGoingAway indicates an endpoint is going away (1001).
	WSCloseGoingAway = 1001
	// WSCloseProtocolError indicates a protocol error (1002).
	WSCloseProtocolError = 1002
	// WSCloseMessageTooBig indicates a received message exceeded limits (1009).
	WSCloseMessageTooBig = 1009

	wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
)

// WSDirection indicates whether a WebSocket message was received or sent.
type WSDirection string

// WebSocket message directions.
const (
	// WSDirectionIn marks a message received from the remote peer.
	WSDirectionIn WSDirection = "in"
	// WSDirectionOut marks a message sent by the local client.
	WSDirectionOut WSDirection = "out"
)

// WSMessageType classifies a logged WebSocket frame or reassembled message.
type WSMessageType string

// WebSocket message types.
const (
	// WSMessageText represents a UTF-8 text message.
	WSMessageText WSMessageType = "text"
	// WSMessageBinary represents a binary message.
	WSMessageBinary WSMessageType = "binary"
	// WSMessagePing represents a ping control frame.
	WSMessagePing WSMessageType = "ping"
	// WSMessagePong represents a pong control frame.
	WSMessagePong WSMessageType = "pong"
	// WSMessageClose represents a close control frame.
	WSMessageClose WSMessageType = "close"
)

// WSMessage represents a timestamped inbound or outbound WebSocket event.
type WSMessage struct {
	Direction WSDirection   `json:"direction"`
	Type      WSMessageType `json:"type"`
	Data      []byte        `json:"data,omitempty"`
	Text      string        `json:"text,omitempty"`
	CloseCode int           `json:"close_code,omitempty"`
	Timestamp time.Time     `json:"timestamp"`
}

// WSOptions configures a pure-Go RFC 6455 WebSocket connection.
type WSOptions struct {
	Limits          Limits
	MaxBuffer       int
	MaxMessageBytes int64
	OnMessage       func(WSMessage)
}

// WSClient is a thread-safe RFC 6455 WebSocket client with a bounded ring buffer
// message log, automatic ping/pong handling, and fragmented frame reassembly.
type WSClient struct {
	conn        net.Conn
	br          *bufio.Reader
	subprotocol string
	maxMsgBytes int64
	onMessage   func(WSMessage)

	writeMu sync.Mutex

	mu          sync.RWMutex
	ring        []WSMessage
	ringStart   int
	ringCount   int
	ringCap     int
	closed      bool
	closeSent   bool
	closeCode   int
	closeReason string
	closeErr    error

	done chan struct{}
}

// DialWS connects to a ws:// or wss:// endpoint, performs the RFC 6455 opening
// handshake, and starts the background frame reader loop.
func DialWS(ctx context.Context, req Request, opts WSOptions) (*WSClient, error) {
	eff := opts.Limits.Effective()

	if req.TLSInsecure && eff.DisallowInsecureTLS {
		return nil, ErrInsecureTLSDisallowed
	}

	parsedURL, err := buildWSURL(req.URL, req.QueryParams, req.Auth)
	if err != nil {
		return nil, err
	}

	isTLS := strings.EqualFold(parsedURL.Scheme, "wss")
	hostPort := parsedURL.Host
	if parsedURL.Port() == "" {
		if isTLS {
			hostPort = net.JoinHostPort(parsedURL.Hostname(), "443")
		} else {
			hostPort = net.JoinHostPort(parsedURL.Hostname(), "80")
		}
	}

	timeout := effectiveTimeout(req.Timeout, opts.Limits.Timeout, eff.Timeout)

	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	rawConn, err := dialWSConn(dialCtx, hostPort, parsedURL.Hostname(), isTLS, req.TLSInsecure, eff)
	if err != nil {
		return nil, err
	}

	if deadline, ok := dialCtx.Deadline(); ok {
		_ = rawConn.SetDeadline(deadline)
	}

	br := bufio.NewReaderSize(rawConn, 16*1024)

	subproto, err := performWSHandshake(rawConn, br, parsedURL, req)
	if err != nil {
		_ = rawConn.Close()
		return nil, err
	}

	_ = rawConn.SetDeadline(time.Time{})

	ringCap := opts.MaxBuffer
	if ringCap <= 0 {
		ringCap = DefaultRingBufferSize
	}

	maxMsg := opts.MaxMessageBytes
	if maxMsg <= 0 {
		maxMsg = eff.MaxResponseBytes
	}

	client := &WSClient{
		conn:        rawConn,
		br:          br,
		subprotocol: subproto,
		maxMsgBytes: maxMsg,
		onMessage:   opts.OnMessage,
		ring:        make([]WSMessage, ringCap),
		ringCap:     ringCap,
		done:        make(chan struct{}),
	}

	go client.readLoop()

	return client, nil
}

func buildWSURL(rawURL string, queryParams []KeyValue, auth AuthConfig) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty WebSocket URL", ErrInvalidURL)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}

	switch strings.ToLower(parsed.Scheme) {
	case "ws", "wss":
	case "http":
		parsed.Scheme = "ws"
	case "https":
		parsed.Scheme = "wss"
	default:
		return nil, fmt.Errorf("%w: unsupported WebSocket scheme %q", ErrInvalidURL, parsed.Scheme)
	}

	if parsed.Host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrInvalidURL)
	}

	q := parsed.Query()
	for _, p := range queryParams {
		if !p.Enabled || p.Key == "" {
			continue
		}

		q.Add(p.Key, p.Value)
	}

	if auth.Type == AuthAPIKey && auth.APIKeyIn == APIKeyInQuery && auth.APIKeyValue != "" {
		name := auth.APIKeyName
		if name == "" {
			name = "api_key"
		}

		q.Set(name, auth.APIKeyValue)
	}

	parsed.RawQuery = q.Encode()

	return parsed, nil
}

func dialWSConn(
	ctx context.Context,
	hostPort string,
	serverName string,
	isTLS bool,
	tlsInsecure bool,
	eff Limits,
) (net.Conn, error) {
	dialFn := eff.DialContext
	if dialFn == nil {
		d := &net.Dialer{
			Timeout:   min(eff.Timeout, 15*time.Second),
			KeepAlive: 30 * time.Second,
		}
		dialFn = d.DialContext
	}

	conn, err := dialFn(ctx, "tcp", hostPort)
	if err != nil {
		return nil, fmt.Errorf("dial WebSocket %s: %w", hostPort, err)
	}

	if !isTLS {
		return conn, nil
	}

	tlsCfg := buildTLSConfig(nil, serverName, tlsInsecure)

	tlsConn := tls.Client(conn, tlsCfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("WebSocket TLS handshake: %w", err)
	}

	return tlsConn, nil
}

func performWSHandshake(conn net.Conn, br *bufio.Reader, target *url.URL, req Request) (string, error) {
	var keyBytes [16]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		return "", fmt.Errorf("generate WebSocket key: %w", err)
	}

	secKey := base64.StdEncoding.EncodeToString(keyBytes[:])
	reqURI := target.RequestURI()
	if reqURI == "" {
		reqURI = "/"
	}

	httpReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return "", fmt.Errorf("build WebSocket handshake request: %w", err)
	}

	applyHeadersAndAuth(httpReq, req.Headers, req.Auth, "")

	hostHeader := target.Host
	if httpReq.Host != "" {
		hostHeader = httpReq.Host
	}

	httpReq.Header.Set("Upgrade", "websocket")
	httpReq.Header.Set("Connection", "Upgrade")
	httpReq.Header.Set("Sec-WebSocket-Version", "13")
	httpReq.Header.Set("Sec-WebSocket-Key", secKey)

	if len(req.Subprotocols) > 0 {
		httpReq.Header.Set("Sec-WebSocket-Protocol", strings.Join(req.Subprotocols, ", "))
	}

	var raw strings.Builder
	raw.WriteString("GET ")
	raw.WriteString(reqURI)
	raw.WriteString(" HTTP/1.1\r\n")
	raw.WriteString("Host: ")
	raw.WriteString(hostHeader)
	raw.WriteString("\r\n")

	if err := httpReq.Header.Write(&raw); err != nil {
		return "", fmt.Errorf("serialize WebSocket handshake headers: %w", err)
	}

	raw.WriteString("\r\n")

	if _, err := io.WriteString(conn, raw.String()); err != nil {
		return "", fmt.Errorf("write WebSocket handshake: %w", err)
	}

	resp, err := http.ReadResponse(br, httpReq)
	if err != nil {
		return "", fmt.Errorf("read WebSocket handshake response: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusSwitchingProtocols {
		return "", fmt.Errorf("WebSocket handshake failed: HTTP %d %s", resp.StatusCode, resp.Status)
	}

	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") {
		return "", errors.New("WebSocket handshake missing Upgrade: websocket header")
	}

	if !headerContainsToken(resp.Header.Get("Connection"), "upgrade") {
		return "", errors.New("WebSocket handshake missing Connection: Upgrade header")
	}

	expectedAccept := rfc6455AcceptKey(secKey)
	if resp.Header.Get("Sec-WebSocket-Accept") != expectedAccept {
		return "", errors.New("WebSocket handshake invalid Sec-WebSocket-Accept")
	}

	return strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Protocol")), nil
}

func headerContainsToken(headerValue, token string) bool {
	for part := range strings.SplitSeq(headerValue, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}

	return false
}

// SendText sends a UTF-8 text frame over the WebSocket connection.
func (c *WSClient) SendText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	deadline, _ := ctx.Deadline()
	payload := []byte(text)
	if err := c.writeFrame(deadline, wsOpText, payload); err != nil {
		return err
	}

	c.recordMessage(WSMessage{
		Direction: WSDirectionOut,
		Type:      WSMessageText,
		Data:      slices.Clone(payload),
		Text:      text,
		Timestamp: time.Now(),
	})

	return nil
}

// SendBinary sends a binary frame over the WebSocket connection.
func (c *WSClient) SendBinary(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	deadline, _ := ctx.Deadline()
	if err := c.writeFrame(deadline, wsOpBinary, data); err != nil {
		return err
	}

	c.recordMessage(WSMessage{
		Direction: WSDirectionOut,
		Type:      WSMessageBinary,
		Data:      slices.Clone(data),
		Timestamp: time.Now(),
	})

	return nil
}

// Ping sends a WebSocket ping control frame (payload max 125 bytes per RFC 6455).
func (c *WSClient) Ping(ctx context.Context, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if len(payload) > 125 {
		return fmt.Errorf("%w: WebSocket ping payload exceeds 125 bytes", ErrInvalidRequest)
	}

	deadline, _ := ctx.Deadline()
	if err := c.writeFrame(deadline, wsOpPing, payload); err != nil {
		return err
	}

	c.recordMessage(WSMessage{
		Direction: WSDirectionOut,
		Type:      WSMessagePing,
		Data:      slices.Clone(payload),
		Text:      string(payload),
		Timestamp: time.Now(),
	})

	return nil
}

// Close initiates a graceful RFC 6455 close handshake and closes the underlying connection.
func (c *WSClient) Close(code int, reason string) error {
	if code <= 0 {
		code = WSCloseNormalClosure
	}

	c.mu.Lock()
	alreadyClosed := c.closed
	alreadySent := c.closeSent
	c.closeSent = true
	if c.closeCode == 0 {
		c.closeCode = code
		c.closeReason = reason
	}
	c.mu.Unlock()

	if alreadyClosed {
		return nil
	}

	if !alreadySent {
		payload := encodeClosePayload(code, reason)
		_ = c.writeFrame(time.Now().Add(2*time.Second), wsOpClose, payload)

		c.recordMessage(WSMessage{
			Direction: WSDirectionOut,
			Type:      WSMessageClose,
			Text:      reason,
			CloseCode: code,
			Timestamp: time.Now(),
		})
	}

	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()

	err := c.conn.Close()
	<-c.done

	return err
}

// Subprotocol returns the subprotocol negotiated during the WebSocket handshake.
func (c *WSClient) Subprotocol() string {
	return c.subprotocol
}

// Done returns a channel that is closed when the WebSocket read loop terminates.
func (c *WSClient) Done() <-chan struct{} {
	return c.done
}

// CloseInfo returns the recorded close status code, reason, and any read error.
func (c *WSClient) CloseInfo() (int, string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.closeCode, c.closeReason, c.closeErr
}

// Messages returns a chronological snapshot of the messages retained in the ring buffer.
func (c *WSClient) Messages() []WSMessage {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]WSMessage, c.ringCount)
	for i := range c.ringCount {
		msg := c.ring[(c.ringStart+i)%c.ringCap]
		msg.Data = slices.Clone(msg.Data)
		out[i] = msg
	}

	return out
}

func (c *WSClient) writeFrame(deadline time.Time, opcode byte, payload []byte) error {
	c.mu.RLock()
	closed := c.closed
	c.mu.RUnlock()

	if closed {
		return ErrClosed
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if !deadline.IsZero() {
		_ = c.conn.SetWriteDeadline(deadline)
		defer func() {
			_ = c.conn.SetWriteDeadline(time.Time{})
		}()
	}

	var maskKey [4]byte
	if _, err := rand.Read(maskKey[:]); err != nil {
		return fmt.Errorf("generate WebSocket frame mask: %w", err)
	}

	header := make([]byte, 0, 14)
	header = append(header, 0x80|(opcode&0x0F))

	n := len(payload)
	switch {
	case n < 126:
		header = append(header, 0x80|byte(n))
	case n <= 0xFFFF:
		header = append(header, 0x80|126)
		header = binary.BigEndian.AppendUint16(header, uint16(n))
	default:
		header = append(header, 0x80|127)
		header = binary.BigEndian.AppendUint64(header, uint64(n))
	}

	header = append(header, maskKey[:]...)

	masked := make([]byte, n)
	for i := range n {
		masked[i] = payload[i] ^ maskKey[i%4]
	}

	if _, err := c.conn.Write(header); err != nil {
		return fmt.Errorf("write WebSocket frame header: %w", err)
	}

	if n > 0 {
		if _, err := c.conn.Write(masked); err != nil {
			return fmt.Errorf("write WebSocket frame payload: %w", err)
		}
	}

	return nil
}

func (c *WSClient) readLoop() {
	defer close(c.done)
	defer func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		_ = c.conn.Close()
	}()

	var (
		fragOpcode byte
		fragBuf    []byte
		inFrag     bool
	)

	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			c.mu.Lock()
			if !c.closed && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
				c.closeErr = err
			}
			c.mu.Unlock()

			return
		}

		// Control frames may arrive interleaved inside fragmented data frames.
		switch opcode {
		case wsOpPing:
			c.recordMessage(WSMessage{
				Direction: WSDirectionIn,
				Type:      WSMessagePing,
				Data:      slices.Clone(payload),
				Text:      string(payload),
				Timestamp: time.Now(),
			})

			if writeErr := c.writeFrame(time.Now().Add(2*time.Second), wsOpPong, payload); writeErr == nil {
				c.recordMessage(WSMessage{
					Direction: WSDirectionOut,
					Type:      WSMessagePong,
					Data:      slices.Clone(payload),
					Text:      string(payload),
					Timestamp: time.Now(),
				})
			}

			continue
		case wsOpPong:
			c.recordMessage(WSMessage{
				Direction: WSDirectionIn,
				Type:      WSMessagePong,
				Data:      slices.Clone(payload),
				Text:      string(payload),
				Timestamp: time.Now(),
			})

			continue
		case wsOpClose:
			code, reason := decodeClosePayload(payload)

			c.recordMessage(WSMessage{
				Direction: WSDirectionIn,
				Type:      WSMessageClose,
				Text:      reason,
				CloseCode: code,
				Timestamp: time.Now(),
			})

			c.mu.Lock()
			c.closeCode = code
			c.closeReason = reason
			shouldEcho := !c.closeSent
			c.closeSent = true
			c.mu.Unlock()

			if shouldEcho {
				_ = c.writeFrame(time.Now().Add(2*time.Second), wsOpClose, encodeClosePayload(code, ""))
			}

			return
		}

		if opcode == wsOpContinuation {
			if !inFrag {
				c.recordCloseErr(errors.New("unexpected WebSocket continuation frame"))
				return
			}

			if int64(len(fragBuf)+len(payload)) > c.maxMsgBytes {
				c.recordCloseErr(ErrResponseTooLarge)
				return
			}

			fragBuf = append(fragBuf, payload...)
			if !fin {
				continue
			}

			c.emitDataMessage(fragOpcode, fragBuf)
			fragBuf = nil
			inFrag = false

			continue
		}

		if opcode != wsOpText && opcode != wsOpBinary {
			c.recordCloseErr(fmt.Errorf("unsupported WebSocket opcode 0x%x", opcode))
			return
		}

		if !fin {
			fragOpcode = opcode
			fragBuf = slices.Clone(payload)
			inFrag = true
			continue
		}

		c.emitDataMessage(opcode, payload)
	}
}

func (c *WSClient) readFrame() (bool, byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
		return false, 0, nil, err
	}

	fin := (hdr[0] & 0x80) != 0
	opcode := hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	length := uint64(hdr[1] & 0x7F)

	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}

		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}

		length = binary.BigEndian.Uint64(ext[:])
	}

	if c.maxMsgBytes > 0 && length > uint64(c.maxMsgBytes) {
		return false, 0, nil, fmt.Errorf("%w: WebSocket frame %d bytes", ErrResponseTooLarge, length)
	}

	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return false, 0, nil, err
		}
	}

	payload := make([]byte, int(length))
	if length > 0 {
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return false, 0, nil, err
		}
	}

	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}

	return fin, opcode, payload, nil
}

func (c *WSClient) emitDataMessage(opcode byte, payload []byte) {
	msg := WSMessage{
		Direction: WSDirectionIn,
		Data:      slices.Clone(payload),
		Timestamp: time.Now(),
	}

	if opcode == wsOpText {
		msg.Type = WSMessageText
		msg.Text = string(payload)
	} else {
		msg.Type = WSMessageBinary
	}

	c.recordMessage(msg)
}

func (c *WSClient) recordCloseErr(err error) {
	c.mu.Lock()
	c.closeErr = err
	c.mu.Unlock()
}

func (c *WSClient) recordMessage(msg WSMessage) {
	c.mu.Lock()
	if c.ringCount < c.ringCap {
		idx := (c.ringStart + c.ringCount) % c.ringCap
		c.ring[idx] = msg
		c.ringCount++
	} else {
		c.ring[c.ringStart] = msg
		c.ringStart = (c.ringStart + 1) % c.ringCap
	}
	cb := c.onMessage
	c.mu.Unlock()

	if cb != nil {
		cb(msg)
	}
}

func encodeClosePayload(code int, reason string) []byte {
	if code < 0 || code > 0xFFFF {
		code = WSCloseNormalClosure
	}

	maxReason := min(len(reason), 123)
	out := make([]byte, 2+maxReason)
	binary.BigEndian.PutUint16(out[:2], uint16(code))
	copy(out[2:], reason[:maxReason])

	return out
}

func decodeClosePayload(payload []byte) (int, string) {
	if len(payload) < 2 {
		return WSCloseNormalClosure, ""
	}

	code := int(binary.BigEndian.Uint16(payload[:2]))
	reason := string(payload[2:])

	return code, reason
}

// rfc6455AcceptKey computes Base64(SHA-1(key + wsGUID)) as mandated by RFC 6455 section 4.2.2.
func rfc6455AcceptKey(key string) string {
	sum := sha1Digest([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// sha1Digest implements FIPS 180-4 SHA-1 solely for the RFC 6455 WebSocket
// handshake key derivation.
func sha1Digest(msg []byte) [20]byte {
	var (
		h0 uint32 = 0x67452301
		h1 uint32 = 0xEFCDAB89
		h2 uint32 = 0x98BADCFE
		h3 uint32 = 0x10325476
		h4 uint32 = 0xC3D2E1F0
	)

	origLenBits := uint64(len(msg)) * 8
	padded := make([]byte, len(msg), len(msg)+72)
	copy(padded, msg)
	padded = append(padded, 0x80)

	for len(padded)%64 != 56 {
		padded = append(padded, 0x00)
	}

	padded = binary.BigEndian.AppendUint64(padded, origLenBits)

	var w [80]uint32
	for chunk := 0; chunk < len(padded); chunk += 64 {
		for i := range 16 {
			w[i] = binary.BigEndian.Uint32(padded[chunk+i*4 : chunk+i*4+4])
		}

		for i := 16; i < 80; i++ {
			w[i] = bits.RotateLeft32(w[i-3]^w[i-8]^w[i-14]^w[i-16], 1)
		}

		a, b, c, d, e := h0, h1, h2, h3, h4

		for i := range 80 {
			var f, k uint32
			switch {
			case i < 20:
				f = (b & c) | ((^b) & d)
				k = 0x5A827999
			case i < 40:
				f = b ^ c ^ d
				k = 0x6ED9EBA1
			case i < 60:
				f = (b & c) | (b & d) | (c & d)
				k = 0x8F1BBCDC
			default:
				f = b ^ c ^ d
				k = 0xCA62C1D6
			}

			temp := bits.RotateLeft32(a, 5) + f + e + k + w[i]
			e = d
			d = c
			c = bits.RotateLeft32(b, 30)
			b = a
			a = temp
		}

		h0 += a
		h1 += b
		h2 += c
		h3 += d
		h4 += e
	}

	var out [20]byte
	binary.BigEndian.PutUint32(out[0:4], h0)
	binary.BigEndian.PutUint32(out[4:8], h1)
	binary.BigEndian.PutUint32(out[8:12], h2)
	binary.BigEndian.PutUint32(out[12:16], h3)
	binary.BigEndian.PutUint32(out[16:20], h4)

	return out
}
