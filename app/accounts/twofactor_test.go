package accounts_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/bootstrap"
)

const password = "Correct horse battery 1!"

// fixture is an app with one verified account and a clock the test moves, so
// a code is computed for a known time step.
type fixture struct {
	app   *vukemtest.App
	acc   *accounts.Accounts
	user  models.User
	clock *vukemtest.FakeClock
}

func newFixture(t *testing.T, env map[string]string) *fixture {
	t.Helper()

	// The middle of a time step, so moving by whole steps stays unambiguous.
	clock := vukemtest.NewFakeClock(time.Date(2026, 6, 1, 12, 0, 15, 0, time.UTC))
	app := vukemtest.New(t, bootstrap.New, vukemtest.Options{Env: env, Clock: clock.Now})

	acc, err := accounts.New(app.App)
	if err != nil {
		t.Fatal(err)
	}

	f := &fixture{app: app, acc: acc, clock: clock}
	f.user = f.createUser(t, "ana@example.com", true)

	return f
}

func (f *fixture) createUser(t *testing.T, email string, verified bool) models.User {
	t.Helper()

	hash, err := f.acc.Hasher.Make(password)
	if err != nil {
		t.Fatal(err)
	}

	u := models.User{Name: "Ana", Email: email, Password: hash}
	if verified {
		u.EmailVerifiedAt.V, u.EmailVerifiedAt.Valid = f.clock.Now(), true
	}

	if err := orm.Create(t.Context(), f.acc.DB, &u); err != nil {
		t.Fatal(err)
	}

	return u
}

func (f *fixture) reload(t *testing.T) models.User {
	t.Helper()

	u, err := orm.QueryOf[models.User](f.acc.DB).Where("id", f.user.ID).First(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return u
}

// code is what the authenticator app shows offset steps away from now.
func (f *fixture) code(t *testing.T, secret string, offset int) string {
	t.Helper()

	step := totp.StepAt(f.clock.Now(), totp.Options{}) + int64(offset)
	c, err := totp.CodeAtStep(secret, step, totp.Options{})
	if err != nil {
		t.Fatal(err)
	}

	return c
}

// enable turns two-factor authentication on and moves the clock past the step
// the confirmation used.
func (f *fixture) enable(t *testing.T) (secret string, recovery []string) {
	t.Helper()

	setup, err := f.acc.BeginTwoFactor(t.Context(), f.user, password)
	if err != nil {
		t.Fatal(err)
	}

	recovery, err = f.acc.ConfirmTwoFactor(t.Context(), f.user, f.code(t, setup.Secret, 0), "")
	if err != nil {
		t.Fatal(err)
	}

	f.user = f.reload(t)
	f.clock.Advance(2 * time.Minute)

	return setup.Secret, recovery
}

func wrongCode(right ...string) string {
	for _, c := range []string{"000000", "111111", "222222", "333333", "444444"} {
		if !strings.Contains(strings.Join(right, " "), c) {
			return c
		}
	}

	return "555555"
}

func (f *fixture) enabled(t *testing.T) bool {
	t.Helper()

	on, err := f.acc.TwoFactorEnabled(t.Context(), f.user.ID)
	if err != nil {
		t.Fatal(err)
	}

	return on
}

// dump returns every value of table as one string, to assert what is at rest.
func (f *fixture) dump(t *testing.T, query string) string {
	t.Helper()

	rows, err := f.acc.DB.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = rows.Close() }()

	var out []string

	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}

		out = append(out, v)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return strings.Join(out, "\n")
}

func TestTwoFactorIsOnOnlyAfterAValidCode(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	ctx := t.Context()

	if _, err := f.acc.BeginTwoFactor(ctx, f.user, "wrong"); !errors.Is(err, accounts.ErrTwoFactorPassword) {
		t.Fatalf("Begin with a wrong password = %v, want ErrTwoFactorPassword", err)
	}

	setup, err := f.acc.BeginTwoFactor(ctx, f.user, password)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(setup.URI, "otpauth://totp/Toolsusy:ana@example.com?") ||
		!strings.Contains(setup.URI, "secret="+setup.Secret) {
		t.Errorf("URI = %q", setup.URI)
	}

	if f.enabled(t) {
		t.Fatal("2FA is on before a code confirmed it")
	}

	if _, err := f.acc.ConfirmTwoFactor(ctx, f.user, wrongCode(f.code(t, setup.Secret, 0)), ""); !errors.Is(
		err, accounts.ErrTwoFactorCode,
	) {
		t.Fatalf("Confirm with a wrong code = %v, want ErrTwoFactorCode", err)
	}

	recovery, err := f.acc.ConfirmTwoFactor(ctx, f.user, f.code(t, setup.Secret, 0), "")
	if err != nil {
		t.Fatal(err)
	}

	if len(recovery) != accounts.RecoveryCodeCount || !f.enabled(t) {
		t.Fatalf("got %d recovery codes, enabled %v", len(recovery), f.enabled(t))
	}

	secrets := f.dump(t, "SELECT secret FROM two_factor_secrets")
	if secrets == "" || strings.Contains(secrets, setup.Secret) {
		t.Errorf("the secret is not encrypted at rest: %q", secrets)
	}

	hashes := f.dump(t, "SELECT hash FROM two_factor_recovery_codes")
	for _, c := range recovery {
		if strings.Contains(hashes, c) || !strings.Contains(hashes, totp.HashRecoveryCode(c)) {
			t.Fatalf("recovery code %q is not stored as its hash only", c)
		}
	}

	if _, err := f.acc.BeginTwoFactor(ctx, f.user, password); !errors.Is(err, accounts.ErrTwoFactorEnabled) {
		t.Errorf("Begin while on = %v, want ErrTwoFactorEnabled: it must not replace the secret", err)
	}

	state, err := f.acc.TwoFactorState(ctx, f.user)
	if err != nil {
		t.Fatal(err)
	}

	if !state.Enabled || state.Setup != nil || state.RecoveryCodesLeft != accounts.RecoveryCodeCount {
		t.Errorf("state = %+v", state)
	}

	for key, value := range map[string]string{"secret": setup.Secret, "recovery code": recovery[0]} {
		if strings.Contains(f.app.Logs(), value) {
			t.Errorf("the %s is in the logs", key)
		}
	}
}

func TestEnablingTwoFactorNeedsAVerifiedAddress(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	squatter := f.createUser(t, "victim@example.com", false)

	// Somebody who signed up with another person's address must not be able
	// to lock the owner out of the account once they reclaim it.
	if _, err := f.acc.BeginTwoFactor(t.Context(), squatter, password); !errors.Is(
		err, accounts.ErrTwoFactorUnverified,
	) {
		t.Fatalf("Begin on an unverified account = %v, want ErrTwoFactorUnverified", err)
	}
}

func TestACodeWorksOnceAndOnlyNearItsTime(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	ctx := t.Context()

	setup, err := f.acc.BeginTwoFactor(ctx, f.user, password)
	if err != nil {
		t.Fatal(err)
	}

	confirmed := f.code(t, setup.Secret, 0)
	if _, err := f.acc.ConfirmTwoFactor(ctx, f.user, confirmed, ""); err != nil {
		t.Fatal(err)
	}

	refused := func(what, code string) {
		t.Helper()

		if err := f.acc.VerifyTwoFactor(ctx, f.user.ID, code, ""); !errors.Is(err, accounts.ErrTwoFactorCode) {
			t.Errorf("%s = %v, want ErrTwoFactorCode", what, err)
		}
	}

	refused("the code that confirmed", confirmed)

	f.clock.Advance(5 * time.Minute)
	refused("a code three steps old", f.code(t, setup.Secret, -3))
	refused("a code three steps ahead", f.code(t, setup.Secret, 3))

	now := f.code(t, setup.Secret, 0)
	if err := f.acc.VerifyTwoFactor(ctx, f.user.ID, now, ""); err != nil {
		t.Fatalf("the current code = %v", err)
	}

	refused("a replayed code", now)
	refused("an older step than the last used", f.code(t, setup.Secret, -1))
}

func race(n int, attempt func() error) (passed int, unexpected []error) {
	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)

	start := make(chan struct{})

	for range n {
		wg.Go(func() {
			<-start

			err := attempt()

			mu.Lock()
			defer mu.Unlock()

			switch {
			case err == nil:
				passed++
			case !errors.Is(err, accounts.ErrTwoFactorCode):
				unexpected = append(unexpected, err)
			}
		})
	}

	close(start)
	wg.Wait()

	return passed, unexpected
}

func TestConcurrentUsesOfOneCodeLetOnlyOnePass(t *testing.T) {
	t.Parallel()

	t.Run("recovery code", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t, nil)
		_, recovery := f.enable(t)
		ctx := context.WithoutCancel(t.Context())

		passed, unexpected := race(8, func() error {
			return f.acc.VerifyTwoFactor(ctx, f.user.ID, "", recovery[0])
		})
		if passed != 1 || len(unexpected) != 0 {
			t.Fatalf("recovery code: %d requests passed (want 1), errors %v", passed, unexpected)
		}

		state, err := f.acc.TwoFactorState(ctx, f.user)
		if err != nil {
			t.Fatal(err)
		}

		if state.RecoveryCodesLeft != accounts.RecoveryCodeCount-1 {
			t.Errorf("%d recovery codes left", state.RecoveryCodesLeft)
		}

		// Lower case and surrounding spaces are how people type them.
		if err := f.acc.VerifyTwoFactor(ctx, f.user.ID, "", " "+strings.ToLower(recovery[1])+" "); err != nil {
			t.Errorf("a typed recovery code = %v", err)
		}
	})

	t.Run("app code", func(t *testing.T) {
		t.Parallel()

		// Separate fixture so failed attempts from the recovery-code race cannot
		// share the in-memory cache throttle bucket (whose TTL uses wall clock).
		f := newFixture(t, nil)
		secret, _ := f.enable(t)
		ctx := context.WithoutCancel(t.Context())

		passed, unexpected := race(8, func() error {
			return f.acc.VerifyTwoFactor(ctx, f.user.ID, f.code(t, secret, 0), "")
		})
		if passed != 1 || len(unexpected) != 0 {
			t.Fatalf("app code: %d requests passed (want 1), errors %v", passed, unexpected)
		}
	})
}

func TestGuessingIsStoppedPerAccountAndTheOwnerIsTold(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	secret, _ := f.enable(t)
	ctx := t.Context()
	wrong := wrongCode(f.code(t, secret, -1), f.code(t, secret, 0), f.code(t, secret, 1))

	for i := range accounts.TwoFactorMaxAttempts {
		if err := f.acc.VerifyTwoFactor(ctx, f.user.ID, wrong, ""); !errors.Is(err, accounts.ErrTwoFactorCode) {
			t.Fatalf("guess %d = %v", i+1, err)
		}
	}

	for range 3 {
		err := f.acc.VerifyTwoFactor(ctx, f.user.ID, f.code(t, secret, 0), "")
		if !errors.Is(err, accounts.ErrTwoFactorThrottled) {
			t.Fatalf("after the budget, even the right code must be refused: %v", err)
		}
	}

	if err := f.acc.CheckTwoFactor(ctx, f.user.ID, f.code(t, secret, 0), ""); errs.Status(err) !=
		http.StatusTooManyRequests {
		t.Errorf("an API or desktop sign-in over the budget = %v, want status 429", err)
	}

	sent := f.app.Mails().SentTo(f.user.Email)
	if len(sent) != 1 || !strings.Contains(sent[0].Subject, "sign-in codes") {
		t.Errorf("mails to the owner = %+v, want exactly one warning", sent)
	}

	// The budget is per account.
	other := f.createUser(t, "bea@example.com", true)
	if _, err := f.acc.BeginTwoFactor(ctx, other, password); err != nil {
		t.Errorf("another account is affected: %v", err)
	}
}

func TestRegeneratingAndDisablingNeedThePasswordAndACode(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	secret, recovery := f.enable(t)
	ctx := t.Context()
	wrong := wrongCode(f.code(t, secret, -1), f.code(t, secret, 0), f.code(t, secret, 1))

	if _, err := f.acc.RegenerateRecoveryCodes(ctx, f.user, "wrong", f.code(t, secret, 0)); !errors.Is(
		err, accounts.ErrTwoFactorPassword,
	) {
		t.Fatalf("Regenerate with a wrong password = %v", err)
	}

	if _, err := f.acc.RegenerateRecoveryCodes(ctx, f.user, password, wrong); !errors.Is(
		err, accounts.ErrTwoFactorCode,
	) {
		t.Fatalf("Regenerate with a wrong code = %v", err)
	}

	fresh, err := f.acc.RegenerateRecoveryCodes(ctx, f.user, password, f.code(t, secret, 0))
	if err != nil {
		t.Fatal(err)
	}

	if err := f.acc.VerifyTwoFactor(ctx, f.user.ID, "", recovery[0]); !errors.Is(err, accounts.ErrTwoFactorCode) {
		t.Errorf("an old recovery code = %v, want refused", err)
	}

	for name, try := range map[string][2]string{
		"wrong password": {"wrong", fresh[0]},
		"wrong code":     {password, wrong},
		"no code":        {password, ""},
	} {
		if err := f.acc.DisableTwoFactor(ctx, f.user, try[0], try[1], ""); err == nil {
			t.Errorf("disabled with %s", name)
		}
	}

	if !f.enabled(t) {
		t.Fatal("2FA was turned off by a refused request")
	}

	// A recovery code is a second factor too: somebody who lost the phone
	// can still turn 2FA off.
	if err := f.acc.DisableTwoFactor(ctx, f.user, password, fresh[0], ""); err != nil {
		t.Fatal(err)
	}

	if f.enabled(t) || f.dump(t, "SELECT hash FROM two_factor_recovery_codes") != "" ||
		f.dump(t, "SELECT secret FROM two_factor_secrets") != "" {
		t.Error("the secret or the codes survived disabling")
	}

	if err := f.acc.VerifyTwoFactor(ctx, f.user.ID, f.code(t, secret, 0), ""); !errors.Is(
		err, accounts.ErrTwoFactorNotEnabled,
	) {
		t.Errorf("Verify after disabling = %v", err)
	}
}

// A desktop sign-in and an API key exchange have no browser session: this is
// the whole second step for them.
func TestCheckTwoFactorFailsClosedWithoutACode(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	ctx := t.Context()

	if err := f.acc.CheckTwoFactor(ctx, f.user.ID, "", ""); err != nil {
		t.Fatalf("an account without 2FA = %v, want nil", err)
	}

	secret, _ := f.enable(t)

	err := f.acc.CheckTwoFactor(ctx, f.user.ID, "", "")
	if !errors.Is(err, accounts.ErrTwoFactorRequired) || errs.Status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("without a code = %v", err)
	}

	err = f.acc.CheckTwoFactor(ctx, f.user.ID, wrongCode(f.code(t, secret, 0)), "")
	if !errors.Is(err, accounts.ErrTwoFactorCode) || errs.Status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("a wrong code = %v", err)
	}

	if err := f.acc.CheckTwoFactor(ctx, f.user.ID, f.code(t, secret, 0), ""); err != nil {
		t.Fatal(err)
	}
}

func TestTurningTwoFactorOnOrOffEndsOtherSignIns(t *testing.T) {
	t.Parallel()

	f := newFixture(t, nil)
	before := f.reload(t).SessionVersion

	if _, _, err := f.acc.Tokens.Create(t.Context(), f.user.AuthID(), "cli", []string{"*"}, time.Hour); err != nil {
		t.Fatal(err)
	}

	remember := func() {
		t.Helper()

		if _, err := f.acc.DB.ExecContext(t.Context(),
			"INSERT INTO remember_tokens (id, user_id, hash, expires_at) VALUES ('r1', '"+f.user.AuthID()+
				"', 'h', '2030-01-01 00:00:00')"); err != nil {
			t.Fatal(err)
		}
	}

	remember()

	secret, _ := f.enable(t)

	if got := f.user.SessionVersion; got != before+1 {
		t.Errorf("session version after enabling = %d, want %d", got, before+1)
	}

	vukemtest.AssertDatabaseCount(t, f.app, "remember_tokens", 0)
	remember()

	if err := f.acc.DisableTwoFactor(t.Context(), f.user, password, f.code(t, secret, 0), ""); err != nil {
		t.Fatal(err)
	}

	if got := f.reload(t).SessionVersion; got != before+2 {
		t.Errorf("session version after disabling = %d, want %d", got, before+2)
	}

	vukemtest.AssertDatabaseCount(t, f.app, "remember_tokens", 0)

	// API keys are a separate credential with their own revoke button.
	vukemtest.AssertDatabaseHas(t, f.app, "access_tokens", map[string]any{
		"user_id": f.user.AuthID(), "revoked_at": nil,
	})
}

func TestWithoutPasswordSignInOnlyTheCodeIsAsked(t *testing.T) {
	t.Parallel()

	f := newFixture(t, map[string]string{"PASSWORD_AUTH": "off"})
	ctx := t.Context()

	if f.acc.TwoFactorNeedsPassword() {
		t.Fatal("asks for a password nobody has")
	}

	setup, err := f.acc.BeginTwoFactor(ctx, f.user, "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.acc.ConfirmTwoFactor(ctx, f.user, f.code(t, setup.Secret, 0), ""); err != nil {
		t.Fatal(err)
	}

	f.clock.Advance(time.Minute)

	if err := f.acc.DisableTwoFactor(ctx, f.user, "", f.code(t, setup.Secret, 0), ""); err != nil {
		t.Fatal(err)
	}
}
