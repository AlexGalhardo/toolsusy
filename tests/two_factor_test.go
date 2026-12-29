package tests

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/social"
	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/bootstrap"
)

const twoFactorEmail = "tfa@example.com"

type twoFactorApp struct {
	app   *vukemtest.App
	acc   *accounts.Accounts
	clock *vukemtest.FakeClock
}

func newTwoFactorApp(t *testing.T, env map[string]string) *twoFactorApp {
	t.Helper()

	// The middle of a time step, and a clock the test moves.
	clock := vukemtest.NewFakeClock(time.Now().UTC().Truncate(30 * time.Second).Add(15 * time.Second))
	app := vukemtest.New(t, bootstrap.New, vukemtest.Options{Env: env, Clock: clock.Now})

	acc, err := accounts.New(app.App)
	if err != nil {
		t.Fatal(err)
	}

	return &twoFactorApp{app: app, acc: acc, clock: clock}
}

// browser is one person's browser: it posts JSON from the app's own pages.
func (a *twoFactorApp) browser(t *testing.T) *vukemtest.Client {
	t.Helper()

	return a.app.Client(t).Inertia("")
}

func (a *twoFactorApp) code(t *testing.T, secret string) string {
	t.Helper()

	c, err := totp.Code(secret, a.clock.Now(), totp.Options{})
	if err != nil {
		t.Fatal(err)
	}

	return c
}

// wrong is a well-formed code that no nearby time step shows.
func (a *twoFactorApp) wrong(t *testing.T, secret string) string {
	t.Helper()

	var near []string

	for offset := -1; offset <= 1; offset++ {
		c, err := totp.Code(secret, a.clock.Now().Add(time.Duration(offset)*30*time.Second), totp.Options{})
		if err != nil {
			t.Fatal(err)
		}

		near = append(near, c)
	}

	for _, c := range []string{"000000", "111111", "222222", "333333"} {
		if !slices.Contains(near, c) {
			return c
		}
	}

	return "444444"
}

func (a *twoFactorApp) user(t *testing.T, email string) models.User {
	t.Helper()

	u, err := orm.QueryOf[models.User](a.acc.DB).Where("email", email).First(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return u
}

// enrol creates a verified account with 2FA on, without HTTP, and moves the
// clock past the step the confirmation used.
func (a *twoFactorApp) enrol(t *testing.T) (secret string, recovery []string) {
	t.Helper()

	u := verifiedUserWith(t, a.app, twoFactorEmail)

	setup, err := a.acc.BeginTwoFactor(t.Context(), u, accountPassword)
	if err != nil {
		t.Fatal(err)
	}

	recovery, err = a.acc.ConfirmTwoFactor(t.Context(), u, a.code(t, setup.Secret), "")
	if err != nil {
		t.Fatal(err)
	}

	a.clock.Advance(time.Minute)

	return setup.Secret, recovery
}

// passwordStep signs in with the password alone and expects the second step.
func (a *twoFactorApp) passwordStep(t *testing.T, email string, remember bool) *vukemtest.Client {
	t.Helper()

	c := a.browser(t)
	c.PostJSON("/login", map[string]any{"email": email, "password": accountPassword, "remember": remember}).
		AssertRedirect("/two-factor-challenge")

	return c
}

// assertNoAccess fails unless c reaches nothing that needs a signed-in person.
func assertNoAccess(t *testing.T, c *vukemtest.Client) {
	t.Helper()

	for _, page := range []string{"/dashboard", "/account", "/account/two-factor", "/tools/image-convert"} {
		c.Get(page).AssertRedirect("/login")
	}

	for _, endpoint := range []string{"/api/v1/me", "/api/v1/tokens", "/api/v1/usage"} {
		c.GetJSON(endpoint).AssertUnauthorized()
	}

	for path, body := range map[string]map[string]any{
		"/account/keys":                      {"device_name": "stolen", "abilities": []string{"pixels:svg"}},
		"/account/link":                      {"code": "AAAA-BBBB", "decision": "approve"},
		"/account/two-factor":                {"password": accountPassword},
		"/account/two-factor/disable":        {"password": accountPassword, "code": "123456"},
		"/account/two-factor/recovery-codes": {"password": accountPassword, "code": "123456"},
	} {
		c.PostJSON(path, body).AssertRedirect("/login")
	}
}

func TestAPasswordAloneDoesNotSignInATwoFactorAccount(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, _ := a.enrol(t)

	c := a.passwordStep(t, twoFactorEmail, true)
	c.Get("/two-factor-challenge").AssertInertia("Auth/TwoFactorChallenge").PropEquals("auth.user", nil)

	if c.CookieValue("remember_web") != "" {
		t.Error("remember me was granted before the second step")
	}

	vukemtest.AssertDatabaseCount(t, a.app, "remember_tokens", 0)
	assertNoAccess(t, c)
	vukemtest.AssertDatabaseCount(t, a.app, "access_tokens", 0)

	// Following a protected link lands on the sign-in page, which ends the
	// attempt: start again, as a person would.
	c = a.browser(t)
	c.Get("/account").AssertRedirect("/login")
	c.PostJSON("/login", map[string]any{"email": twoFactorEmail, "password": accountPassword, "remember": true}).
		AssertRedirect("/two-factor-challenge")

	session, err := a.app.Sessions()
	if err != nil {
		t.Fatal(err)
	}

	before := c.CookieValue(session.CookieName())

	c.PostJSON("/two-factor-challenge", map[string]any{"code": a.code(t, secret)}).AssertRedirect("/account")

	if after := c.CookieValue(session.CookieName()); after == "" || after == before {
		t.Error("the session id did not change when the sign-in completed")
	}

	if c.CookieValue("remember_web") == "" {
		t.Error("remember me was not granted after the second step")
	}

	c.Get("/account").AssertOK()
	c.GetJSON("/api/v1/me").AssertOK()
}

func TestTheSecondStepExpiresAndNeedsThePasswordStep(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, recovery := a.enrol(t)

	// Nobody can jump straight to the second step.
	direct := a.browser(t)
	direct.Get("/two-factor-challenge").AssertRedirect("/login")
	direct.PostJSON("/two-factor-challenge", map[string]any{"code": a.code(t, secret)}).AssertRedirect("/login")
	direct.Get("/account").AssertRedirect("/login")

	c := a.passwordStep(t, twoFactorEmail, false)
	a.clock.Advance(accounts.TwoFactorChallengeTTL + time.Second)

	c.PostJSON("/two-factor-challenge", map[string]any{"code": a.code(t, secret)}).AssertRedirect("/login")
	c.Get("/account").AssertRedirect("/login")

	// Opening the sign-in page abandons the pending step.
	c = a.passwordStep(t, twoFactorEmail, false)
	c.Get("/login").AssertInertia("Auth/Login")
	c.PostJSON("/two-factor-challenge", map[string]any{"recovery_code": recovery[0]}).AssertRedirect("/login")
}

func TestACodeAndARecoveryCodeSignInOnce(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, recovery := a.enrol(t)

	for name, body := range map[string]map[string]any{
		"app code":      {"code": a.code(t, secret)},
		"recovery code": {"recovery_code": recovery[0]},
	} {
		first := a.passwordStep(t, twoFactorEmail, false)
		first.PostJSON("/two-factor-challenge", body).AssertRedirect("/dashboard")

		replay := a.passwordStep(t, twoFactorEmail, false).WithHeader("Referer", "/two-factor-challenge")
		replay.PostJSON("/two-factor-challenge", body).AssertRedirect("/two-factor-challenge")

		field := "errors.code"
		if _, ok := body["recovery_code"]; ok {
			field = "errors.recovery_code"
		}

		replay.Get("/two-factor-challenge").AssertInertia("Auth/TwoFactorChallenge").HasProp(field)
		replay.Get("/account").AssertRedirect("/login")

		if t.Failed() {
			t.Fatalf("the %s case failed", name)
		}
	}
}

func TestGuessingTheSecondStepIsStopped(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, _ := a.enrol(t)

	// Per account: fresh sessions and fresh addresses share one budget.
	var c *vukemtest.Client

	for i := range accounts.TwoFactorMaxAttempts {
		c = a.browser(t).WithIP("198.51.100."+string(rune('1'+i%9))).WithHeader("Referer", "/two-factor-challenge")
		c.PostJSON("/login", map[string]any{"email": twoFactorEmail, "password": accountPassword}).
			AssertRedirect("/two-factor-challenge")
		c.PostJSON("/two-factor-challenge", map[string]any{"code": a.wrong(t, secret)}).
			AssertRedirect("/two-factor-challenge")
	}

	c.PostJSON("/two-factor-challenge", map[string]any{"code": a.code(t, secret)}).
		AssertRedirect("/two-factor-challenge")
	c.Get("/two-factor-challenge").AssertInertia("Auth/TwoFactorChallenge").HasProp("errors.code")
	c.Get("/account").AssertRedirect("/login")

	// Per address: one client cannot keep posting.
	noisy := a.browser(t).WithIP("203.0.113.9")

	var last int

	for range 25 {
		last = noisy.PostJSON("/two-factor-challenge", map[string]any{"code": "000000"}).Status()
	}

	if last != http.StatusTooManyRequests {
		t.Errorf("after 25 posts from one address the status is %d, want 429", last)
	}
}

// The password step must answer alike for an unknown address and a wrong
// password, so it never says which accounts exist or use 2FA.
func TestTheSignInFormDoesNotRevealTwoFactorAccounts(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	a.enrol(t)
	verifiedUserWith(t, a.app, "plain@example.com")

	var answers []string

	for _, email := range []string{twoFactorEmail, "plain@example.com", "nobody@example.com"} {
		c := a.browser(t).WithHeader("Referer", "/login")
		c.PostJSON("/login", map[string]any{"email": email, "password": "wrong"}).AssertRedirect("/login")

		msg, _ := c.Get("/login").AssertInertia("Auth/Login").Prop("errors.email")
		s, _ := msg.(string)
		answers = append(answers, s)

		c.Get("/two-factor-challenge").AssertRedirect("/login")
	}

	if answers[0] == "" || answers[0] != answers[1] || answers[0] != answers[2] {
		t.Errorf("the answers differ: %q", answers)
	}
}

func TestCrossSiteRequestsCannotTouchTwoFactor(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, recovery := a.enrol(t)
	u := a.user(t, twoFactorEmail)

	evil := a.app.Client(t).ActingAs("web", u).
		WithHeader("Sec-Fetch-Site", "cross-site").
		WithHeader("Origin", "https://evil.example")

	for _, path := range []string{
		"/account/two-factor", "/account/two-factor/confirm", "/account/two-factor/disable",
		"/account/two-factor/recovery-codes", "/two-factor-challenge",
	} {
		evil.PostForm(path, url.Values{"password": {accountPassword}, "code": {recovery[0]}}).AssertForbidden()
	}

	on, err := a.acc.TwoFactorEnabled(t.Context(), u.ID)
	if err != nil || !on {
		t.Fatalf("enabled = %v, %v", on, err)
	}

	if err := a.acc.VerifyTwoFactor(t.Context(), u.ID, a.code(t, secret), ""); err != nil {
		t.Errorf("the account changed: %v", err)
	}
}

func TestSocialSignInStopsAtTheSecondStep(t *testing.T) {
	t.Parallel()

	person := social.User{ID: "g-1", Email: twoFactorEmail, EmailVerified: true, Name: "Tfa"}
	a := newTwoFactorApp(t, vukemtest.FakeSocial(person))
	secret, _ := a.enrol(t)

	// Signed in as somebody else: the callback must not leave that account in
	// place while another one waits for its code.
	other := verifiedUserWith(t, a.app, "other@example.com")
	c := a.app.Client(t)
	redirect := c.Get("/auth/google/redirect")
	c.ActingAs("web", other)
	c.Get(redirect.Header("Location")).AssertRedirect("/two-factor-challenge")
	c.Get("/account").AssertRedirect("/login")

	c = a.app.Client(t)
	signIn(t, c).AssertRedirect("/two-factor-challenge")
	assertNoAccess(t, c.Inertia(""))

	c = a.browser(t)
	signIn(t, c).AssertRedirect("/two-factor-challenge")
	c.PostJSON("/two-factor-challenge", map[string]any{"code": a.code(t, secret)}).AssertRedirect("/dashboard")
	c.Get("/account").AssertOK()

	if c.CookieValue("remember_web") != "" {
		t.Error("a social sign-in was remembered without asking")
	}
}

func TestResettingThePasswordNeitherRemovesNorSkipsTwoFactor(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, _ := a.enrol(t)

	// A second step waiting with the old password dies with it.
	waiting := a.passwordStep(t, twoFactorEmail, false)

	c := a.browser(t)
	c.PostJSON("/forgot-password", map[string]any{"email": twoFactorEmail}).AssertRedirect("/forgot-password")

	reset, err := url.Parse(link(t, a.app, twoFactorEmail))
	if err != nil {
		t.Fatal(err)
	}

	c.PostJSON("/reset-password", map[string]any{
		"token": strings.TrimPrefix(reset.Path, "/reset-password/"), "email": twoFactorEmail,
		"password": newPassword, "password_confirmation": newPassword,
	}).AssertRedirect("/login")
	c.Get("/account").AssertRedirect("/login")

	waiting.PostJSON("/two-factor-challenge", map[string]any{"code": a.code(t, secret)}).AssertRedirect("/login")
	waiting.Get("/account").AssertRedirect("/login")

	c = a.browser(t)
	c.PostJSON("/login", map[string]any{"email": twoFactorEmail, "password": newPassword}).
		AssertRedirect("/two-factor-challenge")
	c.Get("/account").AssertRedirect("/login")
}

func TestTurningTwoFactorOnAndOffInTheBrowser(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	u := verifiedUserWith(t, a.app, twoFactorEmail)

	signedIn := func() *vukemtest.Client {
		c := a.browser(t)
		c.PostJSON("/login", map[string]any{"email": u.Email, "password": accountPassword}).
			AssertRedirect("/dashboard")

		return c
	}

	here, elsewhere := signedIn(), signedIn()
	here.WithHeader("Referer", "/account/two-factor")
	here.Get("/account").AssertInertia("Account/Index").PropEquals("two_factor", false)
	here.Get("/account/two-factor").AssertInertia("Account/TwoFactor").
		PropEquals("enabled", false).PropEquals("setup", nil).PropEquals("password_required", true)

	here.PostJSON("/account/two-factor", map[string]any{"password": "wrong"}).AssertRedirect("/account/two-factor")
	here.Get("/account/two-factor").AssertInertia("Account/TwoFactor").HasProp("errors.password").
		PropEquals("setup", nil)

	here.PostJSON("/account/two-factor", map[string]any{"password": accountPassword}).
		AssertRedirect("/account/two-factor")

	pending := here.Get("/account/two-factor")
	pending.AssertHeaderContains("Cache-Control", "no-store")

	page := pending.AssertInertia("Account/TwoFactor")
	raw, _ := page.Prop("setup.secret")
	secret, _ := raw.(string)
	qr, _ := page.Prop("setup.qr")

	if s, _ := qr.(string); !strings.HasPrefix(s, "data:image/svg+xml;base64,") {
		t.Errorf("the QR code is not drawn here: %.60v", qr)
	}

	if secret == "" {
		t.Fatal("no secret to type by hand")
	}

	// Not on yet, so other sessions still work.
	elsewhere.Get("/account").AssertOK()

	here.PostJSON("/account/two-factor/confirm", map[string]any{"code": a.wrong(t, secret)}).
		AssertRedirect("/account/two-factor")
	here.Get("/account/two-factor").AssertInertia("Account/TwoFactor").HasProp("errors.code").
		PropEquals("enabled", false)

	here.PostJSON("/account/two-factor/confirm", map[string]any{"code": a.code(t, secret)}).
		AssertRedirect("/account/two-factor")

	shown := here.Get("/account/two-factor")
	shown.AssertInertia("Account/TwoFactor").PropEquals("enabled", true).PropEquals("setup", nil).
		PropEquals("recovery_codes_left", accounts.RecoveryCodeCount)

	codes := flashedRecoveryCodes(t, shown)
	if len(codes) != accounts.RecoveryCodeCount {
		t.Fatalf("got %d recovery codes", len(codes))
	}

	again := here.Get("/account/two-factor").AssertOK()
	again.AssertDontSee(secret).AssertDontSee(codes[0])

	elsewhere.Get("/account").AssertRedirect("/login")
	here.Get("/account").AssertInertia("Account/Index").PropEquals("two_factor", true)

	if logs := a.app.Logs(); strings.Contains(logs, secret) || strings.Contains(logs, codes[0]) {
		t.Error("the secret or a recovery code is in the logs")
	}

	// New codes need the password and a code.
	here.PostJSON("/account/two-factor/recovery-codes", map[string]any{"password": "wrong", "code": codes[0]}).
		AssertRedirect("/account/two-factor")
	here.Get("/account/two-factor").AssertInertia("Account/TwoFactor").HasProp("errors.password")

	here.PostJSON("/account/two-factor/recovery-codes",
		map[string]any{"password": accountPassword, "code": codes[0]}).AssertRedirect("/account/two-factor")

	fresh := flashedRecoveryCodes(t, here.Get("/account/two-factor"))
	if len(fresh) != accounts.RecoveryCodeCount || slices.Contains(fresh, codes[1]) {
		t.Fatalf("new codes = %d", len(fresh))
	}

	// Turning it off needs both too, and ends the other sessions.
	a.clock.Advance(time.Minute)

	other := a.passwordStep(t, u.Email, false)
	other.PostJSON("/two-factor-challenge", map[string]any{"recovery_code": fresh[0]}).AssertRedirect("/dashboard")

	here.PostJSON("/account/two-factor/disable", map[string]any{"password": accountPassword, "code": "nope"}).
		AssertRedirect("/account/two-factor")
	here.Get("/account/two-factor").AssertInertia("Account/TwoFactor").HasProp("errors.code").
		PropEquals("enabled", true)

	here.PostJSON("/account/two-factor/disable",
		map[string]any{"password": accountPassword, "code": a.code(t, secret)}).AssertRedirect("/account/two-factor")

	here.Get("/account/two-factor").AssertInertia("Account/TwoFactor").PropEquals("enabled", false)
	other.Get("/account").AssertRedirect("/login")
	signedIn().Get("/account").AssertOK()
}

func flashedRecoveryCodes(t *testing.T, res *vukemtest.Response) []string {
	t.Helper()

	raw, ok := res.JSONPath("flash.recovery_codes")
	if !ok {
		t.Fatalf("no recovery codes flashed:\n%.600s", res.Body())
	}

	list, _ := raw.([]any)

	var out []string

	for _, v := range list {
		s, _ := v.(string)
		out = append(out, s)
	}

	return out
}

// Keys issued before 2FA keep working; making a new one from the web needs a
// session that passed both steps.
func TestExistingAPIKeysSurviveTurningTwoFactorOn(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	u := verifiedUserWith(t, a.app, twoFactorEmail)

	key, _, err := a.acc.Tokens.Create(t.Context(), u.AuthID(), "cli", []string{"pixels:svg"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	setup, err := a.acc.BeginTwoFactor(t.Context(), u, accountPassword)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := a.acc.ConfirmTwoFactor(t.Context(), u, a.code(t, setup.Secret), ""); err != nil {
		t.Fatal(err)
	}

	a.app.Client(t).WithToken(key).GetJSON("/api/v1/me").AssertOK()
}

// The migration only adds tables: an account that existed before it signs in
// as it did, and rolling it back and applying it again keeps that account.
func TestTheTwoFactorMigrationLeavesExistingAccountsAlone(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	verifiedUserWith(t, a.app, twoFactorEmail)

	m, err := a.app.Migrator()
	if err != nil {
		t.Fatal(err)
	}

	var reverted []string

	for {
		step, err := m.Rollback(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}

		if len(step) == 0 {
			t.Fatalf("reached bottom of migrations without reverting _create_two_factor_tables (reverted %v)", reverted)
		}

		reverted = append(reverted, step...)
		if strings.HasSuffix(step[len(step)-1], "_create_two_factor_tables") {
			break
		}
	}

	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}

	c := a.browser(t)
	c.PostJSON("/login", map[string]any{"email": twoFactorEmail, "password": accountPassword}).
		AssertRedirect("/dashboard")
	c.Get("/account").AssertOK()
}

// PostgreSQL runs requests in parallel, where SQLite has one writer: the
// single use of a code is checked there too.
func TestOneCodePassesOnceOnPostgres(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, map[string]string{"DATABASE_URL": postgresURL(t)})
	secret, recovery := a.enrol(t)
	u := a.user(t, twoFactorEmail)
	code := a.code(t, secret)

	for name, args := range map[string][2]string{"app code": {code, ""}, "recovery code": {"", recovery[0]}} {
		var (
			wg     sync.WaitGroup
			passed atomic.Int64
		)

		start := make(chan struct{})

		// Both rounds fit in the attempt budget of one account.
		for range accounts.TwoFactorMaxAttempts / 2 {
			wg.Go(func() {
				<-start

				err := a.acc.VerifyTwoFactor(context.Background(), u.ID, args[0], args[1])
				switch {
				case err == nil:
					passed.Add(1)
				case !errors.Is(err, accounts.ErrTwoFactorCode):
					t.Error(err)
				}
			})
		}

		close(start)
		wg.Wait()

		if passed.Load() != 1 {
			t.Errorf("%s: %d requests passed, want 1", name, passed.Load())
		}
	}
}
