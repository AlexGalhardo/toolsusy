package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/AlexGalhardo/vukem/orm"

	"github.com/AlexGalhardo/transylo/app/models"
)

// There is no second-step screen yet, so a password alone must not open an
// account that has two-factor authentication on.
func TestSignInRefusesATwoFactorAccount(t *testing.T) {
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t)})
	signUp(t, b, "a@example.com")

	u, err := orm.QueryOf[models.User](b.accounts.DB).Where("email", "a@example.com").First(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	setup, err := b.accounts.BeginTwoFactor(t.Context(), u, testPassword)
	if err != nil {
		t.Fatal(err)
	}

	code, err := totp.Code(setup.Secret, time.Now(), totp.Options{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := b.accounts.ConfirmTwoFactor(t.Context(), u, code, ""); err != nil {
		t.Fatal(err)
	}

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	if _, err := b.SignIn(t.Context(), "a@example.com", testPassword, true); !errors.Is(err, ErrTwoFactorUnsupported) {
		t.Fatalf("SignIn = %v, want ErrTwoFactorUnsupported", err)
	}

	if _, ok := restored(t, b); ok {
		t.Error("the refused sign-in was remembered")
	}
}
