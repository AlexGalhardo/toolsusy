package apiclientlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestSSEClientParsingCommentsMultilineAndRingBuffer(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sse-tok" || r.Header.Get("Last-Event-ID") != "prev-1" {
			http.Error(w, "missing expected headers", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)

		// Comments, retry, custom event, multi-line data, and CRLF.
		_, _ = fmt.Fprint(w, ": keepalive comment\r\n")
		_, _ = fmt.Fprint(w, "retry: 1500\r\n")
		_, _ = fmt.Fprint(w, "id: evt-1\r\n")
		_, _ = fmt.Fprint(w, "event: status\r\n")
		_, _ = fmt.Fprint(w, "data: line one\r\n")
		_, _ = fmt.Fprint(w, "data: line two\r\n\r\n")
		if flusher != nil {
			flusher.Flush()
		}

		// Stream 15 more events to test bounded ring buffer (capacity 10).
		for i := range 15 {
			_, _ = fmt.Fprintf(w, "id: %d\ndata: msg-%d\n\n", i, i)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	var (
		mu       sync.Mutex
		callback []SSEEvent
	)

	client := NewSSEClient(SSEOptions{
		MaxBuffer:   10,
		LastEventID: "prev-1",
		OnEvent: func(ev SSEEvent) {
			mu.Lock()
			callback = append(callback, ev)
			mu.Unlock()
		},
	})

	err := client.Connect(t.Context(), Request{
		Protocol: ProtocolSSE,
		URL:      srv.URL,
		Auth:     AuthConfig{Type: AuthBearer, Token: "sse-tok"},
	})
	if err != nil {
		t.Fatalf("SSE Connect failed: %v", err)
	}

	mu.Lock()
	cbLen := len(callback)
	first := callback[0]
	mu.Unlock()

	if cbLen != 16 {
		t.Fatalf("callback saw %d events, want 16", cbLen)
	}

	if first.ID != "evt-1" || first.Event != "status" || first.Data != "line one\nline two" || first.RetryMS != 1500 {
		t.Fatalf("unexpected first SSE event: %+v", first)
	}

	stats := client.Stats()
	if stats.EventsReceived != 16 || stats.RetryMS != 1500 || stats.LastEventID != "14" || stats.Connected {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	buffered := client.Events()
	if len(buffered) != 10 {
		t.Fatalf("buffered len = %d, want 10", len(buffered))
	}

	// Events 5..14 should be retained in chronological order.
	for i, ev := range buffered {
		wantID := strconv.Itoa(i + 5)
		if ev.ID != wantID || ev.Event != "message" || ev.Data != "msg-"+wantID {
			t.Fatalf("buffered[%d] = %+v, want id=%s", i, ev, wantID)
		}
	}
}

func TestSSEClientCancellationAndPolicy(t *testing.T) {
	t.Parallel()

	ready := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "data: first\n\n")
		if flusher != nil {
			flusher.Flush()
		}

		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client := NewSSEClient(SSEOptions{
		OnEvent: func(_ SSEEvent) {
			select {
			case ready <- struct{}{}:
			default:
			}
		},
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- client.Connect(ctx, Request{Protocol: ProtocolSSE, URL: srv.URL})
	}()

	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for first SSE event")
	}

	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for SSE cancellation")
	}

	// Policy check.
	strict := NewSSEClient(SSEOptions{Limits: Limits{DisallowInsecureTLS: true}})
	if err := strict.Connect(t.Context(), Request{
		URL:         srv.URL,
		TLSInsecure: true,
	}); !errors.Is(err, ErrInsecureTLSDisallowed) {
		t.Fatalf("expected ErrInsecureTLSDisallowed, got %v", err)
	}
}
