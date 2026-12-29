package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/egoist/mygo/ui"
)

func TestTwoFactorSignInWithAppAndRecoveryCode(t *testing.T) {
	secrets := newMemorySecrets()
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t), Secrets: secrets})
	signUp(t, b, "a@example.com")

	setup, err := b.BeginTwoFactor(t.Context(), testPassword)
	if err != nil {
		t.Fatal(err)
	}

	code, err := totp.Code(setup.Secret, time.Now(), totp.Options{})
	if err != nil {
		t.Fatal(err)
	}

	recoveryCodes, err := b.ConfirmTwoFactor(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}

	if len(recoveryCodes) == 0 {
		t.Fatal("expected recovery codes after confirming 2FA")
	}

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	// Step 1: password alone must not sign in or store a remember token.
	if _, err := b.SignIn(t.Context(), "a@example.com", testPassword, true); !errors.Is(err, ErrTwoFactorRequired) {
		t.Fatalf("SignIn = %v, want ErrTwoFactorRequired", err)
	}

	if _, ok := restored(t, b); ok {
		t.Fatal("pending 2FA sign-in must not be remembered")
	}

	// Wrong code fails and leaves the user signed out.
	if _, err := b.CompleteTwoFactor(t.Context(), "000000", ""); !errors.Is(err, ErrTwoFactorCode) {
		t.Fatalf("CompleteTwoFactor(wrong) = %v, want ErrTwoFactorCode", err)
	}

	// Valid recovery code completes sign-in and stores the remember token.
	u, err := b.CompleteTwoFactor(t.Context(), "", recoveryCodes[0])
	if err != nil {
		t.Fatalf("CompleteTwoFactor(recovery) = %v", err)
	}

	if u.Email != "a@example.com" {
		t.Fatalf("user email = %q, want a@example.com", u.Email)
	}

	if email, ok := restored(t, b); !ok || email != "a@example.com" {
		t.Fatalf("restored after 2FA = %q, %v", email, ok)
	}

	// Regenerating and disabling 2FA work with recovery codes too.
	freshCodes, err := b.RegenerateRecoveryCodes(t.Context(), testPassword, recoveryCodes[1])
	if err != nil {
		t.Fatalf("RegenerateRecoveryCodes = %v", err)
	}

	if len(freshCodes) == 0 {
		t.Fatal("expected regenerated recovery codes")
	}

	if err := b.DisableTwoFactor(t.Context(), testPassword, freshCodes[0]); err != nil {
		t.Fatalf("DisableTwoFactor = %v", err)
	}

	st, err := b.TwoFactorState(t.Context())
	if err != nil || st.Enabled {
		t.Fatalf("TwoFactorState after disable = %+v, %v", st, err)
	}
}

func TestTwoFactorSignInUI(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t), Secrets: newMemorySecrets()})
	signUp(t, b, "a@example.com")

	setup, err := b.BeginTwoFactor(t.Context(), testPassword)
	if err != nil {
		t.Fatal(err)
	}

	code, err := totp.Code(setup.Secret, time.Now(), totp.Options{})
	if err != nil {
		t.Fatal(err)
	}

	recoveryCodes, err := b.ConfirmTwoFactor(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.AuthMode.Set(AuthSignIn)
	app.AuthEmail.Set("a@example.com")
	app.AuthPassword.Set(testPassword)
	app.SubmitAuth()
	waitFor(t, tt, "2FA prompt", func() bool { return !app.AuthBusy.Peek() })

	if app.AuthMode.Peek() != AuthTwoFactor || app.SignedIn.Peek() {
		t.Fatalf("after password: mode=%s signedIn=%v", app.AuthMode.Peek(), app.SignedIn.Peek())
	}

	if !tt.HasText("Two-factor authentication") {
		t.Fatal("expected 2FA screen heading")
	}

	app.AuthUseRecovery.Set(true)
	app.AuthCode.Set(recoveryCodes[0])
	app.SubmitTwoFactor()
	waitFor(t, tt, "2FA verified", func() bool { return !app.AuthBusy.Peek() })

	if !app.SignedIn.Peek() {
		t.Fatalf("expected signed in after 2FA, err=%q", app.AuthError.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
