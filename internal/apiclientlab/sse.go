package apiclientlab

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SSEEvent represents a single parsed Server-Sent Events message.
type SSEEvent struct {
	ID         string    `json:"id,omitempty"`
	Event      string    `json:"event"`
	Data       string    `json:"data"`
	RetryMS    int       `json:"retry_ms,omitempty"`
	ReceivedAt time.Time `json:"received_at"`
}

// SSEStats reports live counters and connection state for an SSEClient.
type SSEStats struct {
	EventsReceived int64  `json:"events_received"`
	BytesReceived  int64  `json:"bytes_received"`
	LastEventID    string `json:"last_event_id,omitempty"`
	RetryMS        int    `json:"retry_ms,omitempty"`
	Connected      bool   `json:"connected"`
}

// SSEOptions configures an SSEClient.
type SSEOptions struct {
	Limits      Limits
	MaxBuffer   int
	LastEventID string
	OnEvent     func(SSEEvent)
}

// SSEClient connects to an HTTP Server-Sent Events endpoint and streams parsed
// events into a bounded ring buffer and optional callback.
type SSEClient struct {
	opts SSEOptions

	mu        sync.RWMutex
	ring      []SSEEvent
	ringStart int
	ringCount int
	ringCap   int
	stats     SSEStats
}

// NewSSEClient constructs an SSEClient with a bounded in-memory ring buffer.
func NewSSEClient(opts SSEOptions) *SSEClient {
	ringCap := opts.MaxBuffer
	if ringCap <= 0 {
		ringCap = DefaultRingBufferSize
	}

	return &SSEClient{
		opts:    opts,
		ring:    make([]SSEEvent, ringCap),
		ringCap: ringCap,
		stats: SSEStats{
			LastEventID: opts.LastEventID,
		},
	}
}

// Connect opens the SSE stream for req and reads events until the server closes
// the stream or ctx is canceled.
func (c *SSEClient) Connect(ctx context.Context, req Request) error {
	eff := c.opts.Limits.Effective()

	if req.TLSInsecure && eff.DisallowInsecureTLS {
		return ErrInsecureTLSDisallowed
	}

	parsedURL, err := buildRequestURL(req.URL, req.QueryParams, req.Auth)
	if err != nil {
		return err
	}

	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	bodyReader, defaultCT, err := buildRequestBody(req.Body)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, parsedURL.String(), bodyReader)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}

	applyHeadersAndAuth(httpReq, req.Headers, req.Auth, defaultCT)

	if httpReq.Header.Get("Accept") == "" {
		httpReq.Header.Set("Accept", "text/event-stream")
	}

	if httpReq.Header.Get("Cache-Control") == "" {
		httpReq.Header.Set("Cache-Control", "no-cache")
	}

	c.mu.RLock()
	lastID := c.stats.LastEventID
	c.mu.RUnlock()

	if lastID != "" && httpReq.Header.Get("Last-Event-ID") == "" {
		httpReq.Header.Set("Last-Event-ID", lastID)
	}

	follow := req.FollowRedirects == nil || *req.FollowRedirects
	client, cleanup, err := buildHTTPClient(eff, req.TLSInsecure, req.UseCookieJar, func(
		next *http.Request,
		via []*http.Request,
	) error {
		if !follow {
			return http.ErrUseLastResponse
		}

		if len(via) > eff.MaxRedirects {
			return fmt.Errorf("%w: exceeded max %d redirects", ErrTooManyRedirects, eff.MaxRedirects)
		}

		if eff.CheckRedirect != nil {
			return eff.CheckRedirect(next, via)
		}

		return nil
	})
	if err != nil {
		return err
	}
	defer cleanup()

	resp, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("connect SSE stream: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
		c.mu.Lock()
		c.stats.Connected = false
		c.mu.Unlock()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SSE endpoint returned HTTP %d", resp.StatusCode)
	}

	c.mu.Lock()
	c.stats.Connected = true
	c.mu.Unlock()

	return c.readStream(ctx, resp.Body, eff.MaxResponseBytes)
}

func (c *SSEClient) readStream(ctx context.Context, body io.Reader, maxEventBytes int64) error {
	reader := bufio.NewReaderSize(body, 16*1024)

	var (
		eventType string
		dataLines []string
		hasData   bool
		retryMS   int
		eventSize int64
	)

	c.mu.RLock()
	lastID := c.stats.LastEventID
	c.mu.RUnlock()

	dispatch := func() {
		if !hasData {
			eventType = ""
			retryMS = 0
			eventSize = 0
			return
		}

		name := eventType
		if name == "" {
			name = "message"
		}

		ev := SSEEvent{
			ID:         lastID,
			Event:      name,
			Data:       strings.Join(dataLines, "\n"),
			RetryMS:    retryMS,
			ReceivedAt: time.Now(),
		}

		c.recordEvent(ev)

		if c.opts.OnEvent != nil {
			c.opts.OnEvent(ev)
		}

		eventType = ""
		dataLines = dataLines[:0]
		hasData = false
		retryMS = 0
		eventSize = 0
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		line, n, eof, err := readSSELine(reader, maxEventBytes)
		if n > 0 {
			c.mu.Lock()
			c.stats.BytesReceived += int64(n)
			c.mu.Unlock()
		}

		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}

			return err
		}

		if line == "" {
			dispatch()
			if eof {
				return nil
			}

			continue
		}

		// Strip UTF-8 BOM if present on the first line.
		line = strings.TrimPrefix(line, "\xef\xbb\xbf")

		// Lines beginning with ':' are SSE comments and are ignored.
		if strings.HasPrefix(line, ":") {
			if eof {
				return nil
			}

			continue
		}

		field, value, hasColon := strings.Cut(line, ":")
		if hasColon && strings.HasPrefix(value, " ") {
			value = value[1:]
		}

		switch field {
		case "event":
			eventType = value
		case "data":
			eventSize += int64(len(value))
			if maxEventBytes > 0 && eventSize > maxEventBytes {
				return fmt.Errorf("%w: SSE event exceeded %d bytes", ErrResponseTooLarge, maxEventBytes)
			}

			dataLines = append(dataLines, value)
			hasData = true
		case "id":
			if !strings.ContainsRune(value, 0) {
				lastID = value
				c.mu.Lock()
				c.stats.LastEventID = lastID
				c.mu.Unlock()
			}
		case "retry":
			if ms, convErr := strconv.Atoi(value); convErr == nil && ms >= 0 {
				retryMS = ms
				c.mu.Lock()
				c.stats.RetryMS = ms
				c.mu.Unlock()
			}
		}

		if eof {
			return nil
		}
	}
}

// readSSELine reads a single line terminated by \r\n, \n, or \r while bounding line length.
func readSSELine(r *bufio.Reader, maxBytes int64) (string, int, bool, error) {
	var (
		buf     strings.Builder
		readLen int
	)

	for {
		b, err := r.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return buf.String(), readLen, true, nil
			}

			return "", readLen, false, fmt.Errorf("read SSE stream: %w", err)
		}

		readLen++

		if b == '\n' {
			return buf.String(), readLen, false, nil
		}

		if b == '\r' {
			next, peekErr := r.Peek(1)
			if peekErr == nil && len(next) == 1 && next[0] == '\n' {
				_, _ = r.ReadByte()
				readLen++
			}

			return buf.String(), readLen, false, nil
		}

		if maxBytes > 0 && int64(buf.Len()+1) > maxBytes {
			return "", readLen, false, fmt.Errorf("%w: SSE line exceeded %d bytes", ErrResponseTooLarge, maxBytes)
		}

		buf.WriteByte(b)
	}
}

func (c *SSEClient) recordEvent(ev SSEEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.stats.EventsReceived++

	if c.ringCount < c.ringCap {
		idx := (c.ringStart + c.ringCount) % c.ringCap
		c.ring[idx] = ev
		c.ringCount++

		return
	}

	c.ring[c.ringStart] = ev
	c.ringStart = (c.ringStart + 1) % c.ringCap
}

// Events returns a chronological snapshot of the events currently retained in
// the bounded ring buffer.
func (c *SSEClient) Events() []SSEEvent {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]SSEEvent, c.ringCount)
	for i := range c.ringCount {
		out[i] = c.ring[(c.ringStart+i)%c.ringCap]
	}

	return out
}

// Stats returns a snapshot of the client's counters and connection status.
func (c *SSEClient) Stats() SSEStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.stats
}
