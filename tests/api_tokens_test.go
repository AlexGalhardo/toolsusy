package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/bootstrap"
)

// createAPIUser creates a user directly, with a verified email or not.
func createAPIUser(t *testing.T, app *vukemtest.App, email string, verified bool) {
	t.Helper()

	acc, err := accounts.New(app.App)
	if err != nil {
		t.Fatal(err)
	}

	h, err := acc.Hasher.Make("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}

	u := models.User{Name: "API User", Email: email, Password: h}
	u.EmailVerifiedAt.V, u.EmailVerifiedAt.Valid = time.Now().UTC(), verified

	if err := orm.Create(t.Context(), acc.DB, &u); err != nil {
		t.Fatal(err)
	}
}

// apiUser creates a verified user directly and returns a token for it.
func apiUser(t *testing.T, app *vukemtest.App, email string) string {
	t.Helper()

	createAPIUser(t, app, email, true)

	r := app.Client(t).PostJSON("/api/v1/tokens", map[string]any{
		"email": email, "password": "correct horse battery", "device_name": "cli",
		"abilities": []string{abilities.ImageConvert},
	}).AssertCreated().AssertJSONPath("type", "Bearer")

	tok, _ := r.JSONPath("token")
	s, _ := tok.(string)

	return s
}

// A token is a login: an unverified address may belong to someone else,
// so the right password is not enough.
func TestAPITokenNeedsVerifiedEmail(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	createAPIUser(t, app, "squatter@example.com", false)

	app.Client(t).PostJSON("/api/v1/tokens", map[string]any{
		"email": "squatter@example.com", "password": "correct horse battery", "device_name": "cli",
		"abilities": []string{abilities.ImageConvert},
	}).AssertForbidden()
	vukemtest.AssertDatabaseCount(t, app, "access_tokens", 0)
}

func TestTokenLifecycle(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	token := apiUser(t, app, "dev@example.com")

	api := app.Client(t).WithToken(token)
	api.GetJSON("/api/v1/me").AssertOK().AssertJSONPath("email", "dev@example.com")

	app.Client(t).GetJSON("/api/v1/me").AssertUnauthorized()
	app.Client(t).PostJSON("/api/v1/tokens", map[string]any{
		"email": "dev@example.com", "password": "wrong", "device_name": "cli",
		"abilities": []string{abilities.ImageConvert},
	}).AssertJSONValidationErrors("email")

	api.Delete("/api/v1/tokens/current").AssertNoContent()
	app.Client(t).WithToken(token).GetJSON("/api/v1/me").AssertUnauthorized()
}

// Passwords longer than 256 characters must be refused at validation before
// Argon2id runs.
func TestIssueTokenRejectsOverlongPassword(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	createAPIUser(t, app, "longpw@example.com", true)

	app.Client(t).PostJSON("/api/v1/tokens", map[string]any{
		"email":       "longpw@example.com",
		"password":    strings.Repeat("a", 257),
		"device_name": "cli",
		"abilities":   []string{abilities.ImageConvert},
	}).AssertUnprocessable().AssertJSONValidationErrors("password")

	vukemtest.AssertDatabaseCount(t, app, "access_tokens", 0)
}

// Distributed password guessing across distinct IPs must hit the per-account
// limiter on POST /api/v1/tokens (20 attempts per 10 minutes per normalized
// email).
func TestIssueTokenPerAccountThrottleAcrossIPs(t *testing.T) {
	t.Parallel()

	app := vukemtest.New(t, bootstrap.New)
	createAPIUser(t, app, "target@example.com", true)

	emails := []string{"target@example.com", " TARGET@example.com ", "Target@Example.com"}

	// 20 attempts spread across 20 distinct IPs: each IP is well under the
	// 5/min per-IP cap, so only the per-account limiter can stop attempt 21.
	for i := range 20 {
		ip := fmt.Sprintf("203.0.113.%d", i+1)
		res := app.Client(t).WithIP(ip).PostJSON("/api/v1/tokens", map[string]any{
			"email":       emails[i%len(emails)],
			"password":    "wrong-password",
			"device_name": "cli",
			"abilities":   []string{abilities.ImageConvert},
		})

		if res.Status() == http.StatusTooManyRequests {
			t.Fatalf("attempt %d from %s was throttled early (429)", i+1, ip)
		}
	}

	app.Client(t).WithIP("198.51.100.99").PostJSON("/api/v1/tokens", map[string]any{
		"email":       "target@example.com",
		"password":    "wrong-password",
		"device_name": "cli",
		"abilities":   []string{abilities.ImageConvert},
	}).AssertStatus(http.StatusTooManyRequests)
}
