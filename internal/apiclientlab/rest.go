package apiclientlab

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

// Execute dispatches a REST, GraphQL, or JSON-RPC 2.0 request and returns its
// normalized HTTP Response.
func Execute(ctx context.Context, req Request, limits Limits) (*Response, error) {
	switch req.Protocol {
	case "", ProtocolREST:
		return ExecuteREST(ctx, req, limits)
	case ProtocolGraphQL:
		built, err := BuildGraphQLRequest(req)
		if err != nil {
			return nil, err
		}

		return ExecuteREST(ctx, built, limits)
	case ProtocolJSONRPC:
		built, err := BuildJSONRPCRequest(req)
		if err != nil {
			return nil, err
		}

		return ExecuteREST(ctx, built, limits)
	case ProtocolGRPC, ProtocolWebSocket, ProtocolSSE:
		return nil, fmt.Errorf("%w: use protocol-specific client for %q", ErrUnsupportedProtocol, req.Protocol)
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedProtocol, req.Protocol)
	}
}

// ExecuteREST executes an HTTP/1.1 or HTTP/2 request with phase-level timing
// telemetry, configurable redirects, cookie jar, body encoding, and size caps.
func ExecuteREST(ctx context.Context, req Request, limits Limits) (*Response, error) {
	eff := limits.Effective()

	if req.TLSInsecure && eff.DisallowInsecureTLS {
		return nil, ErrInsecureTLSDisallowed
	}

	parsedURL, err := buildRequestURL(req.URL, req.QueryParams, req.Auth)
	if err != nil {
		return nil, err
	}

	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	bodyReader, defaultContentType, err := buildRequestBody(req.Body)
	if err != nil {
		return nil, err
	}

	timeout := effectiveTimeout(req.Timeout, limits.Timeout, eff.Timeout)

	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		mu             sync.Mutex
		dnsStart       time.Time
		dnsDur         time.Duration
		connectStart   time.Time
		connectDur     time.Duration
		tlsStart       time.Time
		tlsDur         time.Duration
		firstByteAt    time.Time
		reqStart       time.Time
		redirectCount  int
		hasFirstByteAt bool
	)

	trace := &httptrace.ClientTrace{
		DNSStart: func(_ httptrace.DNSStartInfo) {
			mu.Lock()
			dnsStart = time.Now()
			mu.Unlock()
		},
		DNSDone: func(_ httptrace.DNSDoneInfo) {
			mu.Lock()
			if !dnsStart.IsZero() {
				dnsDur += time.Since(dnsStart)
				dnsStart = time.Time{}
			}
			mu.Unlock()
		},
		ConnectStart: func(_, _ string) {
			mu.Lock()
			connectStart = time.Now()
			mu.Unlock()
		},
		ConnectDone: func(_, _ string, _ error) {
			mu.Lock()
			if !connectStart.IsZero() {
				connectDur += time.Since(connectStart)
				connectStart = time.Time{}
			}
			mu.Unlock()
		},
		TLSHandshakeStart: func() {
			mu.Lock()
			tlsStart = time.Now()
			mu.Unlock()
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, _ error) {
			mu.Lock()
			if !tlsStart.IsZero() {
				tlsDur += time.Since(tlsStart)
				tlsStart = time.Time{}
			}
			mu.Unlock()
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			if !hasFirstByteAt {
				firstByteAt = time.Now()
				hasFirstByteAt = true
			}
			mu.Unlock()
		},
	}

	traceCtx := httptrace.WithClientTrace(callCtx, trace)

	httpReq, err := http.NewRequestWithContext(traceCtx, method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}

	applyHeadersAndAuth(httpReq, req.Headers, req.Auth, defaultContentType)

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
			if err := eff.CheckRedirect(next, via); err != nil {
				return err
			}
		}

		mu.Lock()
		redirectCount = len(via)
		mu.Unlock()

		return nil
	})
	if err != nil {
		return nil, err
	}
	defer cleanup()

	reqStart = time.Now()

	resp, err := client.Do(httpReq)
	if err != nil {
		if errors.Is(err, ErrTooManyRedirects) {
			return nil, err
		}

		return nil, fmt.Errorf("execute HTTP request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	limited := io.LimitReader(resp.Body, eff.MaxResponseBytes+1)

	bodyBytes, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read HTTP response body: %w", err)
	}

	totalDur := time.Since(reqStart)

	truncated := false
	if int64(len(bodyBytes)) > eff.MaxResponseBytes {
		bodyBytes = bodyBytes[:eff.MaxResponseBytes]
		truncated = true
	}

	mu.Lock()
	ttfbDur := time.Duration(0)
	if hasFirstByteAt && firstByteAt.After(reqStart) {
		ttfbDur = firstByteAt.Sub(reqStart)
	}

	timing := Timing{
		DNSMS:   durationMS(dnsDur),
		TCPMS:   durationMS(connectDur),
		TLSMS:   durationMS(tlsDur),
		TTFBMS:  durationMS(ttfbDur),
		TotalMS: durationMS(totalDur),
	}
	finalRedirects := redirectCount
	mu.Unlock()

	headers := make(map[string][]string, len(resp.Header))
	maps.Copy(headers, resp.Header)

	finalURL := parsedURL.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return &Response{
		StatusCode:    resp.StatusCode,
		Status:        resp.Status,
		Proto:         resp.Proto,
		Headers:       headers,
		Body:          bodyBytes,
		ContentType:   resp.Header.Get("Content-Type"),
		SizeBytes:     int64(len(bodyBytes)),
		Truncated:     truncated,
		FinalURL:      finalURL,
		RedirectCount: finalRedirects,
		Timing:        timing,
	}, nil
}

func buildHTTPClient(
	eff Limits,
	tlsInsecure bool,
	useCookieJar bool,
	checkRedirect func(req *http.Request, via []*http.Request) error,
) (*http.Client, func(), error) {
	var (
		client  http.Client
		cleanup = func() {}
	)

	if eff.HTTPClient != nil {
		client = *eff.HTTPClient

		if tlsInsecure {
			if tr, ok := client.Transport.(*http.Transport); ok && tr != nil {
				cloned := tr.Clone()
				applyTLSInsecure(cloned, true)
				client.Transport = cloned
				cleanup = cloned.CloseIdleConnections
			}
		}
	} else {
		dialCtx := eff.DialContext
		if dialCtx == nil {
			dialer := &net.Dialer{
				Timeout:   min(eff.Timeout, 15*time.Second),
				KeepAlive: 30 * time.Second,
			}
			dialCtx = dialer.DialContext
		}

		tr := &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           dialCtx,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          10,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   min(eff.Timeout, 15*time.Second),
			ExpectContinueTimeout: 1 * time.Second,
		}

		if tlsInsecure {
			applyTLSInsecure(tr, true)
		}

		client = http.Client{Transport: tr}
		cleanup = tr.CloseIdleConnections
	}

	client.CheckRedirect = checkRedirect

	if useCookieJar && client.Jar == nil {
		jar, err := cookiejar.New(nil)
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("create cookie jar: %w", err)
		}

		client.Jar = jar
	}

	return &client, cleanup, nil
}

func applyTLSInsecure(tr *http.Transport, insecure bool) {
	tr.TLSClientConfig = buildTLSConfig(tr.TLSClientConfig, "", insecure)
}

func buildTLSConfig(base *tls.Config, serverName string, insecure bool) *tls.Config {
	var cfg *tls.Config
	if base != nil {
		cfg = base.Clone()
	} else {
		cfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	if serverName != "" && cfg.ServerName == "" {
		cfg.ServerName = serverName
	}

	if insecure {
		reflect.ValueOf(cfg).Elem().FieldByName("InsecureSkipVerify").SetBool(true)
	}

	return cfg
}

func buildRequestURL(rawURL string, queryParams []KeyValue, auth AuthConfig) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty URL", ErrInvalidURL)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("%w: unsupported scheme %q", ErrInvalidURL, parsed.Scheme)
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

func buildRequestBody(body BodyConfig) (io.Reader, string, error) {
	switch body.Mode {
	case "", BodyNone:
		return nil, "", nil
	case BodyJSON:
		ct := body.ContentType
		if ct == "" {
			ct = "application/json"
		}

		return strings.NewReader(body.Raw), ct, nil
	case BodyText:
		ct := body.ContentType
		if ct == "" {
			ct = "text/plain; charset=utf-8"
		}

		return strings.NewReader(body.Raw), ct, nil
	case BodyRaw:
		ct := body.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}

		return strings.NewReader(body.Raw), ct, nil
	case BodyForm:
		values := url.Values{}
		for _, f := range body.Form {
			if !f.Enabled || f.Key == "" {
				continue
			}

			values.Add(f.Key, f.Value)
		}

		return strings.NewReader(values.Encode()), "application/x-www-form-urlencoded", nil
	case BodyMultipart:
		return buildMultipartBody(body.Multipart)
	default:
		return nil, "", fmt.Errorf("%w: unsupported body mode %q", ErrInvalidRequest, body.Mode)
	}
}

func buildMultipartBody(fields []MultipartField) (io.Reader, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	for _, f := range fields {
		if !f.Enabled || f.Key == "" {
			continue
		}

		if f.IsFile || f.FilePath != "" || len(f.FileBytes) > 0 {
			if err := writeMultipartFile(mw, f); err != nil {
				_ = mw.Close()
				return nil, "", err
			}

			continue
		}

		if err := mw.WriteField(f.Key, f.Value); err != nil {
			_ = mw.Close()
			return nil, "", fmt.Errorf("write multipart field %q: %w", f.Key, err)
		}
	}

	if err := mw.Close(); err != nil {
		return nil, "", fmt.Errorf("close multipart body: %w", err)
	}

	return &buf, mw.FormDataContentType(), nil
}

func writeMultipartFile(mw *multipart.Writer, f MultipartField) error {
	fileName := f.FileName
	if fileName == "" && f.FilePath != "" {
		fileName = filepath.Base(f.FilePath)
	}

	if fileName == "" {
		fileName = "upload.bin"
	}

	var (
		part io.Writer
		err  error
	)

	if f.ContentType != "" {
		hdr := make(textproto.MIMEHeader)
		hdr.Set(
			"Content-Disposition",
			`form-data; name="`+escapeMultipartQuotes(f.Key)+`"; filename="`+escapeMultipartQuotes(fileName)+`"`,
		)
		hdr.Set("Content-Type", f.ContentType)
		part, err = mw.CreatePart(hdr)
	} else {
		part, err = mw.CreateFormFile(f.Key, fileName)
	}

	if err != nil {
		return fmt.Errorf("create multipart file part %q: %w", f.Key, err)
	}

	if len(f.FileBytes) > 0 || f.FilePath == "" {
		if _, err := part.Write(f.FileBytes); err != nil {
			return fmt.Errorf("write multipart bytes for %q: %w", f.Key, err)
		}

		return nil
	}

	cleanPath := filepath.Clean(f.FilePath)

	file, err := os.Open(cleanPath)
	if err != nil {
		return fmt.Errorf("open multipart file %q: %w", f.FilePath, err)
	}
	defer func() {
		_ = file.Close()
	}()

	if _, err := io.Copy(part, file); err != nil {
		return fmt.Errorf("copy multipart file %q: %w", f.FilePath, err)
	}

	return nil
}

func escapeMultipartQuotes(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return r.Replace(s)
}

func applyHeadersAndAuth(httpReq *http.Request, headers []KeyValue, auth AuthConfig, defaultContentType string) {
	hasContentType := false

	for _, h := range headers {
		if !h.Enabled || strings.TrimSpace(h.Key) == "" {
			continue
		}

		if strings.EqualFold(h.Key, "Host") {
			httpReq.Host = h.Value
			continue
		}

		if strings.EqualFold(h.Key, "Content-Type") {
			hasContentType = true
		}

		httpReq.Header.Add(h.Key, h.Value)
	}

	if !hasContentType && defaultContentType != "" {
		httpReq.Header.Set("Content-Type", defaultContentType)
	}

	applyAuthHeader(httpReq, auth)
}

func applyAuthHeader(httpReq *http.Request, auth AuthConfig) {
	switch auth.Type {
	case "", AuthNone:
		return
	case AuthBearer:
		if auth.Token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+auth.Token)
		}
	case AuthBasic:
		if auth.Username != "" || auth.Password != "" {
			httpReq.SetBasicAuth(auth.Username, auth.Password)
		}
	case AuthAPIKey:
		if auth.APIKeyIn == "" || auth.APIKeyIn == APIKeyInHeader {
			if auth.APIKeyValue != "" {
				name := auth.APIKeyName
				if name == "" {
					name = "X-API-Key"
				}

				httpReq.Header.Set(name, auth.APIKeyValue)
			}
		}
	}
}

func effectiveTimeout(reqTimeout, limitCeiling, fallback time.Duration) time.Duration {
	if reqTimeout <= 0 {
		return fallback
	}

	if limitCeiling > 0 && reqTimeout > limitCeiling {
		return limitCeiling
	}

	return reqTimeout
}

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}
