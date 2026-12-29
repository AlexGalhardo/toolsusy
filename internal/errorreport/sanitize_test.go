package errorreport_test

import (
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

func TestSanitizeZeroSecretAndPIILeaks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		input     string
		private   []string
		forbidden []string
		wantSub   []string
	}{
		{
			name:      "vukem api key",
			input:     "auth failed using key vk_live_9a8b7c6d5e4f3g2h1i.secret_part",
			forbidden: []string{"vk_live", "9a8b7c6d5e4f3g2h1i", "secret_part"},
			wantSub:   []string{"<redacted-api-key>"},
		},
		{
			name: "github tokens all prefixes",
			input: strings.Join([]string{
				"ghp_1234567890abcdefghijklmnop",
				"github_pat_11AAABBBCCC_0123456789abcdef",
				"gho_oauthTokenValue98765",
				"ghu_userToServerToken54321",
				"ghs_serverToServerToken67890",
				"ghr_refreshTokenValue11223",
			}, " "),
			forbidden: []string{
				"ghp_", "github_pat_", "gho_", "ghu_", "ghs_", "ghr_",
				"1234567890", "11AAABBBCCC", "oauthTokenValue", "userToServerToken",
				"serverToServerToken", "refreshTokenValue",
			},
			wantSub: []string{"<redacted-github-token>"},
		},
		{
			name:      "openai and anthropic sk keys",
			input:     "keys: sk-proj-abc123def456 and sk-ant-api03-xyz987uvw654",
			forbidden: []string{"sk-proj", "abc123def456", "sk-ant", "xyz987uvw654"},
			wantSub:   []string{"<redacted-api-key>"},
		},
		{
			name:      "aws access keys",
			input:     "s3 error with AKIAIOSFODNN7EXAMPLE and ASIA1234567890ABCDEF",
			forbidden: []string{"AKIAIOSFODNN7EXAMPLE", "ASIA1234567890ABCDEF"},
			wantSub:   []string{"<redacted-aws-key>"},
		},
		{
			name:      "jwt token",
			input:     "token=eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			forbidden: []string{"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9", "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"},
		},
		{
			name: "http headers authorization cookie set-cookie x-api-key",
			input: strings.Join([]string{
				"Authorization: Bearer top_secret_bearer_token",
				"Proxy-Authorization: Basic dXNlcjpwYXNz",
				"Cookie: session=abc123; csrf=def456",
				"Set-Cookie: sid=superSecretSession; HttpOnly; Path=/",
				"X-API-Key: raw_header_key_value",
			}, "\n"),
			forbidden: []string{
				"top_secret_bearer_token",
				"dXNlcjpwYXNz",
				"abc123",
				"def456",
				"superSecretSession",
				"raw_header_key_value",
			},
			wantSub: []string{
				"Authorization: <redacted>",
				"Cookie: <redacted>",
				"Set-Cookie: <redacted>",
				"X-API-Key: <redacted>",
			},
		},
		{
			name:      "standalone bearer and basic tokens",
			input:     "upstream rejected Bearer myOpaqueToken.123 and Basic Zm9vOmJhcg==",
			forbidden: []string{"myOpaqueToken", "Zm9vOmJhcg=="},
			wantSub:   []string{"Bearer <redacted>", "Basic <redacted>"},
		},
		{
			name:      "passwords in json kv and query",
			input:     `{"password":"JsonPass!99","api_key":"K123"} password=PlainPass42 secret: "QuotedSecret!"`,
			forbidden: []string{"JsonPass!99", "K123", "PlainPass42", "QuotedSecret!"},
			wantSub:   []string{`"password":"<redacted>"`, `password=<redacted>`},
		},
		{
			name:      "email addresses",
			input:     "failed sending mail to alice.smith+alerts@mail.example.co.uk and bob@corp.org",
			forbidden: []string{"alice.smith", "mail.example.co.uk", "bob@corp.org"},
			wantSub:   []string{"<redacted-email>"},
		},
		{
			name:      "ipv4 addresses without breaking semver",
			input:     "v0.13.0 failed reaching 192.168.1.42:8080 and 203.0.113.7",
			forbidden: []string{"192.168.1.42", "203.0.113.7"},
			wantSub:   []string{"v0.13.0", "<redacted-ip>:8080"},
		},
		{
			name:      "ipv6 addresses without breaking timestamps",
			input:     "at 12:34:56 dial tcp [2001:db8::1]:443 and 2001:db8:85a3::8a2e:370:7334 and fe80::1%eth0 and ::ffff:192.0.2.128 and ::1",
			forbidden: []string{"2001:db8", "8a2e:370:7334", "fe80::1", "192.0.2.128", "::1"},
			wantSub:   []string{"12:34:56", "[<redacted-ip>]:443", "<redacted-ip>"},
		},
		{
			name:      "url userinfo and query strings",
			input:     "GET https://alice:s3cr3t@api.example.com:8443/v1/convert?token=abc&email=a@b.com and postgres://dbuser:dbpass@db.internal:5432/app?sslmode=disable",
			forbidden: []string{"alice", "s3cr3t", "token=abc", "a@b.com", "dbuser", "dbpass", "sslmode=disable"},
			wantSub: []string{
				"https://<redacted>@api.example.com:8443/v1/convert?<redacted>",
				"postgres://<redacted>@db.internal:5432/app?<redacted>",
			},
		},
		{
			name:      "relative url query strings",
			input:     "request /api/v1/files/download?signature=deadbeef&expires=1700000000 failed",
			forbidden: []string{"deadbeef", "1700000000"},
			wantSub:   []string{"/api/v1/files/download?<redacted>"},
		},
		{
			name: "windows macos linux home paths preserve extension and strip username",
			input: strings.Join([]string{
				`open C:\Users\Alice\Documents\tax-2026.pdf: permission denied`,
				`read C:/Users/Alice/Desktop/scan.png failed`,
				`open C:\Users\John Doe\My Docs\contract.docx: access denied`,
				`quoted "C:\Users\John Doe\My Docs\budget 2026.xlsx"`,
				`stat /Users/alex/Downloads/clip.mp4: no such file`,
				`open /home/maria/secrets/archive.zip: corrupt`,
				`home C:\Users\Alice and /Users/alex and /home/maria`,
			}, "\n"),
			forbidden: []string{
				"Alice", "John Doe", "alex", "maria",
				"tax-2026", "scan", "contract", "budget 2026", "clip", "archive",
			},
			wantSub: []string{
				"open <user-file>.pdf: permission denied",
				"read <user-file>.png failed",
				"open <user-file>.docx: access denied",
				`quoted "<user-file>.xlsx"`,
				"stat <user-file>.mp4: no such file",
				"open <user-file>.zip: corrupt",
				"home <user-dir> and <user-dir> and <user-dir>",
			},
		},
		{
			name: "repo source paths preserved while home checkout prefix stripped",
			input: strings.Join([]string{
				"relative internal/jobs/worker.go:42",
				"mac /Users/alex/dev/toolsusy/internal/jobs/worker.go:42",
				`win C:\Users\Alice\work\toolsusy\app\controllers\job.go:108`,
			}, "\n"),
			forbidden: []string{"alex", "Alice", "/Users/", `C:\Users\`},
			wantSub: []string{
				"relative internal/jobs/worker.go:42",
				"mac internal/jobs/worker.go:42",
				"win app/controllers/job.go:108",
			},
		},
		{
			name:      "caller supplied private strings",
			input:     "custom server https://my-private-host.lan failed with CustomSecretToken! and CustomSecret",
			private:   []string{"CustomSecret", "CustomSecretToken!", "my-private-host.lan"},
			forbidden: []string{"my-private-host.lan", "CustomSecretToken!", "CustomSecret"},
			wantSub:   []string{"https://<redacted>"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := errorreport.Sanitize(tc.input, tc.private...)
			for _, bad := range tc.forbidden {
				if strings.Contains(got, bad) {
					t.Errorf("Sanitize leaked %q in output:\n%s", bad, got)
				}
			}
			for _, want := range tc.wantSub {
				if !strings.Contains(got, want) {
					t.Errorf("Sanitize output missing %q:\n%s", want, got)
				}
			}
		})
	}
}

func TestSanitizeMapAndLines(t *testing.T) {
	t.Parallel()

	m := errorreport.SanitizeMap(map[string]string{
		"tool":          "pdf-to-png",
		"input_path":    `C:\Users\Alice\Documents\secret.pdf`,
		"user_password": "plainValueWithoutEquals",
		"api_token":     "arbitrary-value",
		"github_pat":    "arbitrary-pat-value",
	})

	if m["tool"] != "pdf-to-png" {
		t.Fatalf("tool = %q, want pdf-to-png", m["tool"])
	}
	if m["input_path"] != "<user-file>.pdf" {
		t.Fatalf("input_path = %q, want <user-file>.pdf", m["input_path"])
	}
	if m["user_password"] != "<redacted>" {
		t.Fatalf("user_password = %q, want <redacted>", m["user_password"])
	}
	if m["api_token"] != "<redacted>" {
		t.Fatalf("api_token = %q, want <redacted>", m["api_token"])
	}
	if m["github_pat"] != "<redacted>" {
		t.Fatalf("github_pat = %q, want <redacted>", m["github_pat"])
	}

	lines := errorreport.SanitizeLines([]string{
		"Bearer my_secret_token",
		"ok line internal/jobs/worker.go:42",
	})
	if len(lines) != 2 {
		t.Fatalf("len(lines) = %d, want 2", len(lines))
	}
	if strings.Contains(lines[0], "my_secret_token") {
		t.Fatalf("line 0 leaked secret: %q", lines[0])
	}
	if lines[1] != "ok line internal/jobs/worker.go:42" {
		t.Fatalf("line 1 = %q, want preserved repo path", lines[1])
	}
}
