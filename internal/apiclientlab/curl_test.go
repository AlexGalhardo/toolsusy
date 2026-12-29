package apiclientlab

import (
	"net/http"
	"strings"
	"testing"
)

func TestParseCURLFeaturesAndMultiline(t *testing.T) {
	t.Parallel()

	cmd := "curl -Lk -X POST \\\n" +
		"  -H 'Content-Type: application/json' \\\n" +
		"  -H 'Authorization: Bearer secret-token-99' \\\n" +
		"  -A 'ToolsusyTest/1.0' \\\n" +
		"  --data-raw '{\"name\":\"alice\",\"note\":\"it'\\''s ok\"}' \\\n" +
		"  'https://api.example.test/v1/users?active=true&role=admin'"

	req, err := ParseCURL(cmd)
	if err != nil {
		t.Fatalf("ParseCURL failed: %v", err)
	}

	if req.Method != http.MethodPost {
		t.Fatalf("method = %q, want POST", req.Method)
	}

	if req.URL != "https://api.example.test/v1/users" {
		t.Fatalf("url = %q", req.URL)
	}

	if !req.TLSInsecure || req.FollowRedirects == nil || !*req.FollowRedirects {
		t.Fatalf("expected TLSInsecure and FollowRedirects true")
	}

	if req.Auth.Type != AuthBearer || req.Auth.Token != "secret-token-99" {
		t.Fatalf("auth = %+v", req.Auth)
	}

	if req.Body.Mode != BodyJSON || !strings.Contains(req.Body.Raw, "it's ok") {
		t.Fatalf("body = %+v", req.Body)
	}

	if len(req.QueryParams) != 2 {
		t.Fatalf("expected 2 query params, got %+v", req.QueryParams)
	}

	// Multipart + Basic auth + PowerShell continuation.
	psCmd := "curl.exe -u 'admin:p@ss' `\n  -F 'title=report' `\n  -F 'file=@/tmp/doc.pdf;type=application/pdf' `\n  'https://upload.example.test/files'"
	mpReq, err := ParseCURL(psCmd)
	if err != nil {
		t.Fatalf("ParseCURL PowerShell failed: %v", err)
	}

	if mpReq.Method != http.MethodPost || mpReq.Auth.Type != AuthBasic || mpReq.Auth.Username != "admin" ||
		mpReq.Auth.Password != "p@ss" {
		t.Fatalf("unexpected mpReq auth/method: %+v", mpReq)
	}

	if mpReq.Body.Mode != BodyMultipart || len(mpReq.Body.Multipart) != 2 {
		t.Fatalf("unexpected multipart body: %+v", mpReq.Body)
	}

	if !mpReq.Body.Multipart[1].IsFile || mpReq.Body.Multipart[1].FilePath != "/tmp/doc.pdf" ||
		mpReq.Body.Multipart[1].ContentType != "application/pdf" {
		t.Fatalf("unexpected file part: %+v", mpReq.Body.Multipart[1])
	}
}

func TestFormatCURLShellsMaskingAndRoundTrip(t *testing.T) {
	t.Parallel()

	follow := true
	orig := Request{
		Protocol:        ProtocolREST,
		Method:          http.MethodPut,
		URL:             "https://api.example.test/v1/items",
		QueryParams:     []KeyValue{{Key: "env", Value: "prod", Enabled: true}},
		Headers:         []KeyValue{{Key: "X-Custom", Value: "o'clock", Enabled: true}},
		Auth:            AuthConfig{Type: AuthBearer, Token: "super-secret-value"},
		Body:            BodyConfig{Mode: BodyJSON, Raw: `{"msg":"don't break"}`},
		FollowRedirects: &follow,
		TLSInsecure:     true,
	}

	// Masked POSIX output must never contain secret.
	maskedPOSIX, err := FormatCURL(orig, CURLFormatOptions{
		Shell:       CURLShellPOSIX,
		MaskSecrets: true,
		Multiline:   true,
	})
	if err != nil {
		t.Fatalf("FormatCURL masked POSIX failed: %v", err)
	}

	if strings.Contains(maskedPOSIX, "super-secret-value") || !strings.Contains(maskedPOSIX, "Bearer ***") {
		t.Fatalf("secret not masked in POSIX cURL: %s", maskedPOSIX)
	}

	// Masked PowerShell output.
	maskedPS, err := FormatCURL(orig, CURLFormatOptions{
		Shell:       CURLShellPowerShell,
		MaskSecrets: true,
		Multiline:   true,
	})
	if err != nil {
		t.Fatalf("FormatCURL PowerShell failed: %v", err)
	}

	if !strings.HasPrefix(maskedPS, "curl.exe") || !strings.Contains(maskedPS, "o''clock") ||
		strings.Contains(maskedPS, "super-secret-value") {
		t.Fatalf("unexpected PowerShell cURL: %s", maskedPS)
	}

	// Unmasked POSIX round-trip.
	unmasked, err := FormatCURL(orig, CURLFormatOptions{Shell: CURLShellPOSIX})
	if err != nil {
		t.Fatalf("FormatCURL unmasked failed: %v", err)
	}

	parsed, err := ParseCURL(unmasked)
	if err != nil {
		t.Fatalf("ParseCURL round-trip failed: %v\ncmd: %s", err, unmasked)
	}

	if parsed.Method != orig.Method || parsed.URL != orig.URL || parsed.Auth.Token != orig.Auth.Token ||
		parsed.Body.Raw != orig.Body.Raw || !parsed.TLSInsecure {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", parsed, orig)
	}
}
