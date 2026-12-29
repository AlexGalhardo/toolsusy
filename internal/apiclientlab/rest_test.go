package apiclientlab

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecuteRESTMethodsAuthAndBodies(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"method":       r.Method,
				"query":        r.URL.Query().Get("q"),
				"api_key_q":    r.URL.Query().Get("key"),
				"auth":         r.Header.Get("Authorization"),
				"custom":       r.Header.Get("X-Test"),
				"content_type": r.Header.Get("Content-Type"),
				"body":         string(body),
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		case "/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			file, hdr, err := r.FormFile("doc")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			defer file.Close()

			data, _ := io.ReadAll(file)
			memFile, memHdr, err := r.FormFile("mem")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			defer memFile.Close()

			memData, _ := io.ReadAll(memFile)
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]string{
				"note":     r.FormValue("note"),
				"doc_name": hdr.Filename,
				"doc_body": string(data),
				"mem_name": memHdr.Filename,
				"mem_body": string(memData),
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// JSON POST with Bearer auth and query params.
	resp, err := ExecuteREST(t.Context(), Request{
		Protocol: ProtocolREST,
		Method:   http.MethodPost,
		URL:      srv.URL + "/echo",
		QueryParams: []KeyValue{
			{Key: "q", Value: "hello", Enabled: true},
			{Key: "ignored", Value: "no", Enabled: false},
		},
		Headers: []KeyValue{
			{Key: "X-Test", Value: "yes", Enabled: true},
		},
		Auth: AuthConfig{Type: AuthBearer, Token: "tok-123"},
		Body: BodyConfig{Mode: BodyJSON, Raw: `{"ok":true}`},
	}, Limits{})
	if err != nil {
		t.Fatalf("ExecuteREST JSON failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	if resp.Timing.TotalMS < 0 || resp.Timing.TTFBMS < 0 {
		t.Fatalf("invalid timing: %+v", resp.Timing)
	}

	var got map[string]string
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("decode echo: %v", err)
	}

	if got["method"] != http.MethodPost || got["query"] != "hello" || got["auth"] != "Bearer tok-123" ||
		got["custom"] != "yes" || got["body"] != `{"ok":true}` || !strings.Contains(got["content_type"], "application/json") {
		t.Fatalf("unexpected echo: %+v", got)
	}

	// Form-urlencoded with Basic auth.
	formResp, err := ExecuteREST(t.Context(), Request{
		Method: http.MethodPost,
		URL:    srv.URL + "/echo",
		Auth:   AuthConfig{Type: AuthBasic, Username: "u", Password: "p"},
		Body: BodyConfig{
			Mode: BodyForm,
			Form: []KeyValue{{Key: "a", Value: "1 2", Enabled: true}},
		},
	}, Limits{})
	if err != nil {
		t.Fatalf("ExecuteREST form failed: %v", err)
	}

	if err := json.Unmarshal(formResp.Body, &got); err != nil {
		t.Fatalf("decode form echo: %v", err)
	}

	if !strings.HasPrefix(got["auth"], "Basic ") || got["body"] != "a=1+2" {
		t.Fatalf("unexpected form echo: %+v", got)
	}

	// API key in query.
	apiResp, err := ExecuteREST(t.Context(), Request{
		Method: http.MethodGet,
		URL:    srv.URL + "/echo",
		Auth:   AuthConfig{Type: AuthAPIKey, APIKeyName: "key", APIKeyValue: "k99", APIKeyIn: APIKeyInQuery},
	}, Limits{})
	if err != nil {
		t.Fatalf("ExecuteREST apikey query failed: %v", err)
	}

	if err := json.Unmarshal(apiResp.Body, &got); err != nil {
		t.Fatalf("decode apikey echo: %v", err)
	}

	if got["api_key_q"] != "k99" {
		t.Fatalf("api_key_q = %q, want k99", got["api_key_q"])
	}

	// Multipart with real file + in-memory bytes.
	tmpFile := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(tmpFile, []byte("disk-content"), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	mpResp, err := ExecuteREST(t.Context(), Request{
		Method: http.MethodPost,
		URL:    srv.URL + "/upload",
		Body: BodyConfig{
			Mode: BodyMultipart,
			Multipart: []MultipartField{
				{Key: "note", Value: "hi", Enabled: true},
				{Key: "doc", FilePath: tmpFile, IsFile: true, ContentType: "text/plain", Enabled: true},
				{Key: "mem", FileName: "blob.bin", FileBytes: []byte("mem-content"), IsFile: true, Enabled: true},
			},
		},
	}, Limits{})
	if err != nil {
		t.Fatalf("ExecuteREST multipart failed: %v", err)
	}

	if err := json.Unmarshal(mpResp.Body, &got); err != nil {
		t.Fatalf("decode multipart echo: %v", err)
	}

	if got["note"] != "hi" || got["doc_name"] != "sample.txt" || got["doc_body"] != "disk-content" ||
		got["mem_name"] != "blob.bin" || got["mem_body"] != "mem-content" {
		t.Fatalf("unexpected multipart echo: %+v", got)
	}
}

func TestExecuteRESTTLSAndInsecurePolicy(t *testing.T) {
	t.Parallel()

	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("secure-ok"))
	}))
	defer tlsSrv.Close()

	// Strict policy rejects TLSInsecure.
	_, err := ExecuteREST(t.Context(), Request{
		Method:      http.MethodGet,
		URL:         tlsSrv.URL,
		TLSInsecure: true,
	}, Limits{DisallowInsecureTLS: true})
	if !errors.Is(err, ErrInsecureTLSDisallowed) {
		t.Fatalf("err = %v, want ErrInsecureTLSDisallowed", err)
	}

	// Self-signed cert fails without TLSInsecure.
	if _, err := ExecuteREST(t.Context(), Request{
		Method: http.MethodGet,
		URL:    tlsSrv.URL,
	}, Limits{}); err == nil {
		t.Fatalf("expected TLS verification error against self-signed server")
	}

	// Succeeds with TLSInsecure: true.
	resp, err := ExecuteREST(t.Context(), Request{
		Method:      http.MethodGet,
		URL:         tlsSrv.URL,
		TLSInsecure: true,
	}, Limits{})
	if err != nil {
		t.Fatalf("ExecuteREST TLSInsecure failed: %v", err)
	}

	if string(resp.Body) != "secure-ok" {
		t.Fatalf("body = %q, want secure-ok", string(resp.Body))
	}
}

func TestExecuteRESTRedirectsCookiesSizeCapAndDialHook(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/r1":
			http.Redirect(w, r, "/r2", http.StatusFound)
		case "/r2":
			http.Redirect(w, r, "/r3", http.StatusFound)
		case "/r3":
			http.Redirect(w, r, "/done", http.StatusFound)
		case "/done":
			_, _ = w.Write([]byte("arrived"))
		case "/setcookie":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc"})
			http.Redirect(w, r, "/checkcookie", http.StatusFound)
		case "/checkcookie":
			c, err := r.Cookie("sid")
			if err != nil {
				_, _ = w.Write([]byte("none"))
				return
			}

			_, _ = w.Write([]byte(c.Value))
		case "/big":
			_, _ = w.Write([]byte(strings.Repeat("A", 8192)))
		case "/slow":
			time.Sleep(250 * time.Millisecond)
			_, _ = w.Write([]byte("late"))
		}
	}))
	defer srv.Close()

	// Follow redirects within limit.
	resp, err := ExecuteREST(t.Context(), Request{
		URL: srv.URL + "/r1",
	}, Limits{MaxRedirects: 5})
	if err != nil {
		t.Fatalf("redirect follow failed: %v", err)
	}

	if resp.RedirectCount != 3 || string(resp.Body) != "arrived" || !strings.HasSuffix(resp.FinalURL, "/done") {
		t.Fatalf(
			"unexpected redirect result: count=%d final=%q body=%q",
			resp.RedirectCount,
			resp.FinalURL,
			string(resp.Body),
		)
	}

	// Exceed redirect cap.
	_, err = ExecuteREST(t.Context(), Request{
		URL: srv.URL + "/r1",
	}, Limits{MaxRedirects: 2})
	if !errors.Is(err, ErrTooManyRedirects) {
		t.Fatalf("err = %v, want ErrTooManyRedirects", err)
	}

	// FollowRedirects = false returns 302.
	noFollow := false
	resp, err = ExecuteREST(t.Context(), Request{
		URL:             srv.URL + "/r1",
		FollowRedirects: &noFollow,
	}, Limits{})
	if err != nil {
		t.Fatalf("no-redirect failed: %v", err)
	}

	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}

	// Cookie jar toggle.
	withJar, err := ExecuteREST(t.Context(), Request{
		URL:          srv.URL + "/setcookie",
		UseCookieJar: true,
	}, Limits{})
	if err != nil {
		t.Fatalf("cookie jar failed: %v", err)
	}

	if string(withJar.Body) != "abc" {
		t.Fatalf("withJar body = %q, want abc", string(withJar.Body))
	}

	withoutJar, err := ExecuteREST(t.Context(), Request{
		URL:          srv.URL + "/setcookie",
		UseCookieJar: false,
	}, Limits{})
	if err != nil {
		t.Fatalf("without cookie jar failed: %v", err)
	}

	if string(withoutJar.Body) != "none" {
		t.Fatalf("withoutJar body = %q, want none", string(withoutJar.Body))
	}

	// Oversized response cap.
	capped, err := ExecuteREST(t.Context(), Request{
		URL: srv.URL + "/big",
	}, Limits{MaxResponseBytes: 1024})
	if err != nil {
		t.Fatalf("size-capped request failed: %v", err)
	}

	if !capped.Truncated || capped.SizeBytes != 1024 || len(capped.Body) != 1024 {
		t.Fatalf("expected truncated 1024-byte body, got truncated=%v size=%d len=%d",
			capped.Truncated, capped.SizeBytes, len(capped.Body))
	}

	// Custom DialContext hook (Plan 018 SSRF boundary plug-in).
	sentinelBlocked := errors.New("ssrf blocked")
	_, err = ExecuteREST(t.Context(), Request{
		URL: srv.URL + "/done",
	}, Limits{
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return nil, sentinelBlocked
		},
	})
	if !errors.Is(err, sentinelBlocked) {
		t.Fatalf("expected custom DialContext error, got %v", err)
	}

	// Timeout enforcement.
	_, err = ExecuteREST(t.Context(), Request{
		URL:     srv.URL + "/slow",
		Timeout: 50 * time.Millisecond,
	}, Limits{})
	if err == nil {
		t.Fatalf("expected timeout error")
	}
}
