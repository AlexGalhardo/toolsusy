package desktopui

import (
	"errors"
	"slices"
	"strings"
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

func TestTwoFactorSettingsSetupRegenerateAndDisableUI(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t), Secrets: newMemorySecrets()})
	signUp(t, b, "settings-2fa@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	tt := ui.NewTester(app.View, 1366, 1600)
	t.Cleanup(tt.Close)

	app.OpenSettings()
	tt.Frame()

	// 1. Begin 2FA setup.
	if err := tt.Click("Set up"); err != nil {
		t.Fatalf("click Set up: %v", err)
	}
	tt.Frame()

	app.twoFA.password.Set(testPassword)
	tt.Frame()

	if err := tt.Click("Continue"); err != nil {
		t.Fatalf("click Continue: %v", err)
	}
	waitFor(t, tt, "2FA setup secret", func() bool {
		return !app.twoFA.busy.Peek() && app.twoFA.action.Peek() == "confirm"
	})

	secret := app.twoFA.setupSecret.Peek()
	if secret == "" {
		t.Fatalf("expected setup secret, err=%q", app.twoFA.err.Peek())
	}

	// 2. Confirm setup with TOTP code.
	code, err := totp.Code(secret, time.Now(), totp.Options{})
	if err != nil {
		t.Fatal(err)
	}
	app.twoFA.code.Set(code)
	tt.Frame()

	if err := tt.Click("Enable two-factor"); err != nil {
		t.Fatalf("click Enable two-factor: %v", err)
	}
	waitFor(t, tt, "2FA enabled", func() bool {
		return !app.twoFA.busy.Peek() && app.twoFA.enabled.Peek()
	})

	firstCodes := slices.Clone(app.twoFA.newCodes.Peek())
	if len(firstCodes) != 8 {
		t.Fatalf("expected 8 initial recovery codes, got %d", len(firstCodes))
	}
	firstJoined := strings.Join(firstCodes, "\n")
	if !tt.HasText(firstJoined) {
		t.Fatalf("expected initial recovery codes in UI, texts=%q", tt.Texts())
	}

	// 3. Regenerate immediately while 8 old codes are still visible (8 -> 8).
	// Verify DynamicOn re-renders with the new codes and updates the Copy button closure.
	app.twoFA.password.Set(testPassword)
	app.twoFA.code.Set(firstCodes[0])
	app.regenerateTwoFactorCodes()
	waitFor(t, tt, "2FA codes regenerated", func() bool {
		return !app.twoFA.busy.Peek() && !slices.Equal(app.twoFA.newCodes.Peek(), firstCodes)
	})

	secondCodes := slices.Clone(app.twoFA.newCodes.Peek())
	if len(secondCodes) != 8 || slices.Equal(secondCodes, firstCodes) {
		t.Fatalf("expected 8 fresh recovery codes, got %v", secondCodes)
	}
	secondJoined := strings.Join(secondCodes, "\n")
	if !tt.HasText(secondJoined) {
		t.Fatalf("expected new recovery codes in UI, texts=%q", tt.Texts())
	}
	if tt.HasText(firstJoined) {
		t.Fatal("stale revoked recovery codes are still rendered in UI")
	}

	if err := tt.Click("Copy codes"); err != nil {
		t.Fatalf("click Copy codes: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != secondJoined {
		t.Fatalf("clipboard copied stale codes: got %q, want %q", got, secondJoined)
	}

	// Clicking "New codes" clears visible codes before entering regen form.
	if err := tt.Click("New codes"); err != nil {
		t.Fatalf("click New codes: %v", err)
	}
	tt.Frame()
	if len(app.twoFA.newCodes.Peek()) != 0 || app.twoFA.action.Peek() != "regen" {
		t.Fatalf("after clicking New codes: len=%d action=%q", len(app.twoFA.newCodes.Peek()), app.twoFA.action.Peek())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()

	// 4. Disable 2FA via UI.
	if err := tt.Click("Turn off"); err != nil {
		t.Fatalf("click Turn off: %v", err)
	}
	tt.Frame()

	app.twoFA.password.Set(testPassword)
	app.twoFA.code.Set(secondCodes[0])
	tt.Frame()

	if err := tt.Click("Turn off two-factor"); err != nil {
		t.Fatalf("click Turn off two-factor: %v", err)
	}
	waitFor(t, tt, "2FA disabled", func() bool {
		return !app.twoFA.busy.Peek() && !app.twoFA.enabled.Peek()
	})

	if len(app.twoFA.newCodes.Peek()) != 0 {
		t.Fatalf("expected recovery codes cleared after disable, got %v", app.twoFA.newCodes.Peek())
	}

	checkHygiene(t, tt)
}
