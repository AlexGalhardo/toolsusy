package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/middleware"
	"github.com/AlexGalhardo/vukem/openapi"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/router"
	"github.com/AlexGalhardo/vukem/ulid"
	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/controllers/apiv1"
	"github.com/AlexGalhardo/toolsusy/bootstrap"
	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
	"github.com/AlexGalhardo/toolsusy/internal/apiclientstore"
	"github.com/AlexGalhardo/toolsusy/internal/httpx"
)

func appWithEnv(t *testing.T, extra map[string]string) *vukemtest.App {
	t.Helper()

	return vukemtest.New(t, bootstrap.New, vukemtest.Options{
		Env: extra,
	})
}

func TestAPIClientRelayDisabledByDefaultReturns403(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	key := issueKey(t, app, "relay-off@example.com", abilities.APIClientSend)

	res := app.Client(t).WithToken(key).PostJSON("/api/v1/apiclient/send", map[string]any{
		"request": map[string]any{
			"protocol": "rest",
			"method":   "GET",
			"url":      "https://example.com/health",
		},
	})
	res.AssertForbidden()
	res.AssertHeaderContains("Content-Type", "application/problem+json")

	introspect := app.Client(t).WithToken(key).PostJSON("/api/v1/apiclient/graphql/introspect", map[string]any{
		"url": "https://example.com/graphql",
	})
	introspect.AssertForbidden()
}

func TestAPIClientRelayRequiresAbilityForAPIKeys(t *testing.T) {
	t.Parallel()

	app := appWithEnv(t, map[string]string{"APICLIENT_RELAY": "on"})
	narrowKey := issueKey(t, app, "no-relay-ability@example.com", abilities.ImageConvert)

	app.Client(t).WithToken(narrowKey).PostJSON("/api/v1/apiclient/send", map[string]any{
		"request": map[string]any{
			"protocol": "rest",
			"method":   "GET",
			"url":      "https://example.com",
		},
	}).AssertForbidden()
}

func TestAPIClientRelayBlocksAllSSRFTargetsAndInsecureTLS(t *testing.T) {
	t.Parallel()

	app := appWithEnv(t, map[string]string{"APICLIENT_RELAY": "on"})
	key := issueKey(t, app, "ssrf-guard@example.com", abilities.APIClientSend)

	blockedCases := []struct {
		name       string
		targetURL  string
		wantStatus []int
	}{
		{"ipv4_loopback", "http://127.0.0.1:8080/admin", []int{http.StatusForbidden}},
		{"localhost", "http://localhost:8080/admin", []int{http.StatusForbidden}},
		{"cloud_metadata", "http://169.254.169.254/latest/meta-data/", []int{http.StatusForbidden}},
		{"ipv6_loopback", "http://[::1]:8080/secret", []int{http.StatusForbidden}},
		{"ipv4_mapped_loopback", "http://[::ffff:127.0.0.1]/secret", []int{http.StatusForbidden}},
		{"rfc1918_10", "http://10.0.0.1/internal", []int{http.StatusForbidden}},
		{"rfc1918_172", "http://172.16.0.5/internal", []int{http.StatusForbidden}},
		{"rfc1918_192", "http://192.168.1.1/router", []int{http.StatusForbidden}},
		{"cgnat", "http://100.64.0.1/cgnat", []int{http.StatusForbidden}},
		{"ipv6_ula", "http://[fc00::1]/ula", []int{http.StatusForbidden}},
		{"ipv6_link_local", "http://[fe80::1]/link", []int{http.StatusForbidden}},
		{"unspecified_v4", "http://0.0.0.0/zero", []int{http.StatusForbidden}},
		{"file_scheme", "file:///etc/passwd", []int{http.StatusUnprocessableEntity}},
		{"gopher_scheme", "gopher://127.0.0.1:70/_", []int{http.StatusUnprocessableEntity}},
	}

	for _, tc := range blockedCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := app.Client(t).WithToken(key).PostJSON("/api/v1/apiclient/send", map[string]any{
				"request": map[string]any{
					"protocol": "rest",
					"method":   "GET",
					"url":      tc.targetURL,
				},
			})

			matched := false
			for _, want := range tc.wantStatus {
				if res.Status() == want {
					matched = true
					break
				}
			}

			if !matched {
				t.Fatalf("%s (%s): status = %d, want one of %v; body = %s",
					tc.name, tc.targetURL, res.Status(), tc.wantStatus, res.Body())
			}
		})
	}

	t.Run("tls_insecure_disallowed", func(t *testing.T) {
		t.Parallel()

		res := app.Client(t).WithToken(key).PostJSON("/api/v1/apiclient/send", map[string]any{
			"request": map[string]any{
				"protocol":     "rest",
				"method":       "GET",
				"url":          "https://example.com/",
				"tls_insecure": true,
			},
		})
		res.AssertUnprocessable()
	})

	t.Run("server_filepath_disallowed", func(t *testing.T) {
		t.Parallel()

		res := app.Client(t).WithToken(key).PostJSON("/api/v1/apiclient/send", map[string]any{
			"request": map[string]any{
				"protocol": "rest",
				"method":   "POST",
				"url":      "https://example.com/upload",
				"body": map[string]any{
					"mode": "multipart",
					"multipart": []map[string]any{
						{
							"key":       "file",
							"file_path": "/etc/passwd",
							"is_file":   true,
							"enabled":   true,
						},
					},
				},
			},
		})
		res.AssertUnprocessable()
	})

	t.Run("graphql_introspect_blocks_ssrf", func(t *testing.T) {
		t.Parallel()

		res := app.Client(t).WithToken(key).PostJSON("/api/v1/apiclient/graphql/introspect", map[string]any{
			"url": "http://169.254.169.254/latest/meta-data/",
		})
		res.AssertForbidden()
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestAPIClientRelayBlocksHTTP302RedirectToLoopback(t *testing.T) {
	t.Parallel()

	// Simulated upstream that lives at a public hostname and responds with an
	// HTTP 302 redirecting to 127.0.0.1. If CheckRedirect failed to block it,
	// loopbackHit would become true.
	loopbackHit := false
	fakeClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Hostname() == "127.0.0.1" {
				loopbackHit = true
			}

			rec := httptest.NewRecorder()
			rec.Header().Set("Location", "http://127.0.0.1/internal-secret")
			rec.WriteHeader(http.StatusFound)

			return rec.Result(), nil
		}),
	}

	// Mount a test-only relay route backed by the exact production APIClient
	// controller with our redirect-producing upstream client.
	testRoute := func(r *router.Router, app *vukem.App) error {
		acc, err := accounts.New(app)
		if err != nil {
			return err
		}

		db, err := app.DB()
		if err != nil {
			return err
		}

		store, err := apiclientstore.New(apiclientstore.Options{
			DB:    db,
			IDs:   ulid.NewGenerator(),
			Crypt: app.Crypt,
			Now:   app.Now,
		})
		if err != nil {
			return err
		}

		h := apiv1.NewAPIClient(store, true, fakeClient)
		r.Group("/api/v1/test-relay", func(g *router.Group) {
			g.Use(middleware.JSONOnly(), httpx.AcceptAPIKeyHeader, auth.Required(acc.Web, acc.API))
			g.Post("/send", h.Send).Doc(openapi.Skip{})
		})

		return nil
	}

	app := vukemtest.New(t, bootstrap.New, vukemtest.Options{
		AppOptions: []vukem.Option{vukem.WithRoutes(testRoute)},
	})

	key := issueKey(t, app, "redir-test@example.com", abilities.APIClientSend)

	res := app.Client(t).WithToken(key).PostJSON("/api/v1/test-relay/send", map[string]any{
		"request": map[string]any{
			"protocol": "rest",
			"method":   "GET",
			"url":      "https://public.example.com/start",
		},
	})
	res.AssertForbidden()

	if loopbackHit {
		t.Fatal("redirect to 127.0.0.1 was followed instead of blocked")
	}

	// Also prove apiclientlab.Execute directly blocks 302 -> 127.0.0.1 with RelayLimits.
	_, execErr := apiclientlab.Execute(t.Context(), apiclientlab.Request{
		Protocol: apiclientlab.ProtocolREST,
		Method:   http.MethodGet,
		URL:      "https://public.example.com/start",
	}, apiv1.RelayLimits(fakeClient))
	if execErr == nil {
		t.Fatal("expected apiclientlab.Execute to block 302 redirect to 127.0.0.1")
	}
}

func TestValidateRelayIPMatrix(t *testing.T) {
	t.Parallel()

	blocked := []string{
		"127.0.0.1",
		"127.255.255.254",
		"::1",
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.5",
		"::ffff:169.254.169.254",
		"10.0.0.1",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.1.1",
		"169.254.169.254",
		"fe80::1",
		"100.64.0.1",
		"100.127.255.254",
		"fc00::1",
		"fd12:3456:789a::1",
		"0.0.0.0",
		"::",
		"224.0.0.1",
		"ff02::1",
		"255.255.255.255",
		"64:ff9b::127.0.0.1",
	}

	for _, raw := range blocked {
		addr := netip.MustParseAddr(raw)
		if err := apiv1.ValidateRelayIP(addr); err == nil {
			t.Errorf("ValidateRelayIP(%s) = nil, want error", raw)
		}
	}

	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"93.184.216.34",
		"2606:2800:220:1:248:1893:25c8:1946",
	}

	for _, raw := range allowed {
		addr := netip.MustParseAddr(raw)
		if err := apiv1.ValidateRelayIP(addr); err != nil {
			t.Errorf("ValidateRelayIP(%s) = %v, want nil", raw, err)
		}
	}
}

func TestAPIClientCRUDUserIsolationAndSecretMasking(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	aliceKey := issueKey(t, app, "alice-crud@example.com", abilities.APIClientSend)
	bobKey := issueKey(t, app, "bob-crud@example.com", abilities.APIClientSend)

	alice := app.Client(t).WithToken(aliceKey)
	bob := app.Client(t).WithToken(bobKey)

	// 1. Collections CRUD + isolation.
	createdCol := alice.PostJSON("/api/v1/apiclient/collections", map[string]any{
		"name":        "Alice APIs",
		"description": "Private collection",
	}).AssertCreated()

	colIDVal, _ := createdCol.JSONPath("id")
	colID, _ := colIDVal.(string)
	if colID == "" {
		t.Fatal("missing collection id")
	}

	alice.GetJSON("/api/v1/apiclient/collections").AssertOK().AssertJSONCount("data", 1)
	bob.GetJSON("/api/v1/apiclient/collections").AssertOK().AssertJSONCount("data", 0)
	bob.PutJSON("/api/v1/apiclient/collections/"+colID, map[string]any{"name": "Hijacked"}).AssertNotFound()
	bob.Delete("/api/v1/apiclient/collections/" + colID).AssertNotFound()

	alice.PutJSON("/api/v1/apiclient/collections/"+colID, map[string]any{
		"name":        "Alice APIs v2",
		"description": "Updated",
	}).AssertOK().AssertJSONPath("name", "Alice APIs v2")

	// 2. Saved Requests CRUD + isolation.
	createdReq := alice.PostJSON("/api/v1/apiclient/requests", map[string]any{
		"collection_id": colID,
		"name":          "Get Profile",
		"protocol":      "rest",
		"method":        "GET",
		"url":           "https://api.example.com/profile",
		"config": map[string]any{
			"auth": map[string]any{
				"type":  "bearer",
				"token": "super-secret-request-bearer-999",
			},
		},
	}).AssertCreated()

	reqIDVal, _ := createdReq.JSONPath("id")
	reqID, _ := reqIDVal.(string)

	alice.GetJSON("/api/v1/apiclient/requests?collection_id="+colID).AssertOK().AssertJSONCount("data", 1)
	bob.GetJSON("/api/v1/apiclient/requests").AssertOK().AssertJSONCount("data", 0)
	bob.Delete("/api/v1/apiclient/requests/" + reqID).AssertNotFound()

	// Verify saved request config secret is encrypted in DB row (never plaintext).
	db, err := app.DB()
	if err != nil {
		t.Fatal(err)
	}

	savedRow, err := orm.QueryOf[apiclientstore.SavedRequest](db).Where("id", reqID).First(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(savedRow.ConfigJSON, "super-secret-request-bearer-999") {
		t.Fatal("plaintext request secret leaked in api_requests.config_json")
	}

	// 3. Environments CRUD + secret encryption + GET masking + isolation.
	const secretVal = "sk_live_never_leak_this_secret_42"

	createdEnv := alice.PostJSON("/api/v1/apiclient/environments", map[string]any{
		"name":      "Production",
		"is_active": true,
		"vars": []map[string]any{
			{"key": "BASE_URL", "value": "https://api.example.com", "secret": false, "enabled": true},
			{"key": "API_TOKEN", "value": secretVal, "secret": true, "enabled": true},
		},
	}).AssertCreated()

	createdEnv.AssertDontSee(secretVal)

	envIDVal, _ := createdEnv.JSONPath("id")
	envID, _ := envIDVal.(string)

	envList := alice.GetJSON("/api/v1/apiclient/environments").AssertOK()
	envList.AssertJSONCount("data", 1)
	envList.AssertDontSee(secretVal)
	envList.AssertJSONPath("data.0.vars.0.value", "https://api.example.com")
	envList.AssertJSONPath("data.0.vars.1.value", "")
	envList.AssertJSONPath("data.0.vars.1.has_value", true)

	// Verify raw DB column does not contain plaintext secret value.
	envRow, err := orm.QueryOf[apiclientstore.Environment](db).Where("id", envID).First(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(envRow.VarsJSON, secretVal) {
		t.Fatal("plaintext secret variable leaked in api_environments.vars_json")
	}

	bob.GetJSON("/api/v1/apiclient/environments").AssertOK().AssertJSONCount("data", 0)
	bob.PutJSON("/api/v1/apiclient/environments/"+envID+"/active", map[string]any{}).AssertNotFound()
	bob.Delete("/api/v1/apiclient/environments/" + envID).AssertNotFound()

	alice.PutJSON("/api/v1/apiclient/environments/"+envID+"/active", map[string]any{}).AssertOK()

	// 4. History record + list + clear + isolation.
	alice.PostJSON("/api/v1/apiclient/history", map[string]any{
		"protocol":    "rest",
		"method":      "GET",
		"url":         "https://api.example.com/items?api_key=leak-me-not",
		"status_code": 200,
		"duration_ms": 42,
		"bytes_out":   256,
		"request_snapshot": map[string]any{
			"headers": []map[string]any{
				{"key": "Authorization", "value": "Bearer super-secret-hdr"},
			},
		},
	}).AssertCreated()

	hist := alice.GetJSON("/api/v1/apiclient/history").AssertOK()
	hist.AssertJSONCount("data", 1)
	hist.AssertDontSee("leak-me-not")
	hist.AssertDontSee("super-secret-hdr")

	bob.GetJSON("/api/v1/apiclient/history").AssertOK().AssertJSONCount("data", 0)

	alice.Delete("/api/v1/apiclient/history").AssertNoContent()
	alice.GetJSON("/api/v1/apiclient/history").AssertOK().AssertJSONCount("data", 0)

	// Cleanup CRUD deletes.
	alice.Delete("/api/v1/apiclient/requests/" + reqID).AssertNoContent()
	alice.Delete("/api/v1/apiclient/collections/" + colID).AssertNoContent()
	alice.Delete("/api/v1/apiclient/environments/" + envID).AssertNoContent()
}

func TestTelemetryEndpointsSanitizeAndNeverLeakToken(t *testing.T) {
	t.Parallel()

	// Mock GitHub API server for POST /api/v1/telemetry/token/test.
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer github_pat_valid_test_token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{"full_name": "AlexGalhardo/toolsusy"}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
	defer gh.Close()

	app := appWithEnv(t, map[string]string{
		"TELEMETRY_GITHUB_BASE_URL": gh.URL,
	})
	user := verifiedUser(t, app)
	client := app.Client(t).ActingAs("web", user)

	// Unauthenticated callers are rejected.
	app.Client(t).GetJSON("/api/v1/telemetry").AssertUnauthorized()

	// Initial state: enabled by default, no token, empty recent list.
	initial := client.GetJSON("/api/v1/telemetry").AssertOK()
	initial.AssertJSONPath("enabled", true)
	initial.AssertJSONPath("has_token", false)
	initial.AssertJSONCount("recent", 0)

	// Record a browser error carrying secrets & user paths; verify sanitization.
	const leakedKey = "vk_abc123.secretvalue999"

	recorded := client.PostJSON("/api/v1/telemetry/browser-error", map[string]any{
		"area":    "web",
		"target":  "Tools/ApiClient",
		"message": `Failed with Authorization: Bearer topsecret and ` + leakedKey + ` at C:\Users\alice\secret.pdf`,
		"url":     "https://tools.example.com/tools/api-client?token=mysecretquery",
	}).AssertCreated()
	recorded.AssertJSONPath("recorded", true)
	recorded.AssertDontSee(leakedKey)
	recorded.AssertDontSee("topsecret")
	recorded.AssertDontSee("alice")
	recorded.AssertDontSee("mysecretquery")

	// Save GitHub token and prove GET /api/v1/telemetry NEVER returns the raw token.
	const pat = "github_pat_valid_test_token"

	client.PutJSON("/api/v1/telemetry/token", map[string]any{"token": pat}).
		AssertOK().
		AssertJSONPath("has_token", true).
		AssertDontSee(pat)

	afterSave := client.GetJSON("/api/v1/telemetry").AssertOK()
	afterSave.AssertJSONPath("has_token", true)
	afterSave.AssertJSONCount("recent", 1)
	afterSave.AssertDontSee(pat)

	// Test saved token against mock GitHub API.
	client.PostJSON("/api/v1/telemetry/token/test", map[string]any{}).
		AssertOK().
		AssertJSONPath("ok", true)

	// Toggle enabled off and confirm browser errors are ignored when disabled.
	client.PutJSON("/api/v1/telemetry/enabled", map[string]any{"enabled": false}).
		AssertOK().
		AssertJSONPath("enabled", false)

	client.PostJSON("/api/v1/telemetry/browser-error", map[string]any{
		"message": "should not be recorded while disabled",
	}).AssertOK().AssertJSONPath("recorded", false)

	// Delete token.
	client.Delete("/api/v1/telemetry/token").AssertOK().AssertJSONPath("has_token", false)
	client.PostJSON("/api/v1/telemetry/token/test", map[string]any{}).AssertUnprocessable()
}
