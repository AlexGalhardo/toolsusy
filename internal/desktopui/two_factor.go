package desktopui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/app/accounts"
	"github.com/AlexGalhardo/transylo/app/models"
)

var (
	// ErrTwoFactorRequired means the password matched and a TOTP or recovery
	// code is now required to finish signing in.
	ErrTwoFactorRequired = accounts.ErrTwoFactorRequired
	// ErrTwoFactorCode is a wrong, expired, or already-used 2FA code.
	ErrTwoFactorCode = accounts.ErrTwoFactorCode
	// ErrTwoFactorPassword is a wrong password for a 2FA settings action.
	ErrTwoFactorPassword = accounts.ErrTwoFactorPassword
	// ErrTwoFactorThrottled means too many failed 2FA attempts occurred.
	ErrTwoFactorThrottled = accounts.ErrTwoFactorThrottled
	// ErrTwoFactorExpired means the 5-minute sign-in challenge window lapsed.
	ErrTwoFactorExpired = errors.New("desktopui: the two-factor sign-in challenge expired")
)

type pendingTwoFactor struct {
	user     models.User
	remember bool
	since    time.Time
}

// CompleteTwoFactor finishes a sign-in that stopped at ErrTwoFactorRequired.
func (b *Backend) CompleteTwoFactor(ctx context.Context, code, recovery string) (models.User, error) {
	b.mu.Lock()
	p := b.pending2FA
	b.mu.Unlock()

	if p == nil || !b.accounts.TwoFactorChallengeOpen(p.since) {
		b.CancelTwoFactor()

		return models.User{}, ErrTwoFactorExpired
	}

	if err := b.accounts.VerifyTwoFactor(ctx, p.user.ID, code, recovery); err != nil {
		return models.User{}, err
	}

	b.CancelTwoFactor()

	user, err := orm.QueryOf[models.User](b.accounts.DB).Find(ctx, p.user.ID)
	if err != nil {
		return models.User{}, fmt.Errorf("desktopui: load verified user: %w", err)
	}

	return user, b.startSession(ctx, user, p.remember)
}

// CancelTwoFactor discards any pending sign-in second step.
func (b *Backend) CancelTwoFactor() {
	b.mu.Lock()
	b.pending2FA = nil
	b.mu.Unlock()
}

func (b *Backend) currentUser(ctx context.Context) (models.User, error) {
	b.mu.RLock()
	id := b.user
	b.mu.RUnlock()

	if id == 0 {
		return models.User{}, ErrSignedOut
	}

	user, err := orm.QueryOf[models.User](b.accounts.DB).Find(ctx, id)
	if err != nil {
		return models.User{}, fmt.Errorf("desktopui: load signed-in user: %w", err)
	}

	return user, nil
}

func (b *Backend) hasRememberedToken() bool {
	if b.secrets == nil {
		return false
	}

	_, err := b.secrets.Get(b.rememberKey())

	return err == nil
}

func (b *Backend) refreshRememberIfSet(ctx context.Context, userID int64, wasRemembered bool) {
	if !wasRemembered {
		return
	}

	user, err := orm.QueryOf[models.User](b.accounts.DB).Find(ctx, userID)
	if err != nil {
		return
	}

	_ = b.remember(ctx, user)
}

// TwoFactorState returns the signed-in account's 2FA status.
func (b *Backend) TwoFactorState(ctx context.Context) (accounts.TwoFactorState, error) {
	user, err := b.currentUser(ctx)
	if err != nil {
		return accounts.TwoFactorState{}, err
	}

	return b.accounts.TwoFactorState(ctx, user)
}

// BeginTwoFactor starts enrolment for the signed-in account.
func (b *Backend) BeginTwoFactor(ctx context.Context, password string) (accounts.TwoFactorSetup, error) {
	user, err := b.currentUser(ctx)
	if err != nil {
		return accounts.TwoFactorSetup{}, err
	}

	return b.accounts.BeginTwoFactor(ctx, user, password)
}

// ConfirmTwoFactor enables 2FA with the first authenticator code and returns
// the eight single-use recovery codes.
func (b *Backend) ConfirmTwoFactor(ctx context.Context, code string) ([]string, error) {
	user, err := b.currentUser(ctx)
	if err != nil {
		return nil, err
	}

	wasRemembered := b.hasRememberedToken()

	codes, err := b.accounts.ConfirmTwoFactor(ctx, user, code, "")
	if err != nil {
		return nil, err
	}

	b.refreshRememberIfSet(ctx, user.ID, wasRemembered)

	return codes, nil
}

// RegenerateRecoveryCodes replaces all recovery codes for the signed-in account.
func (b *Backend) RegenerateRecoveryCodes(ctx context.Context, password, code string) ([]string, error) {
	user, err := b.currentUser(ctx)
	if err != nil {
		return nil, err
	}

	return b.accounts.RegenerateRecoveryCodes(ctx, user, password, code)
}

// DisableTwoFactor turns 2FA off for the signed-in account.
func (b *Backend) DisableTwoFactor(ctx context.Context, password, code string) error {
	user, err := b.currentUser(ctx)
	if err != nil {
		return err
	}

	wasRemembered := b.hasRememberedToken()

	if err := b.accounts.DisableTwoFactor(ctx, user, password, code, ""); err != nil {
		return err
	}

	b.refreshRememberIfSet(ctx, user.ID, wasRemembered)

	return nil
}

// twoFactorState holds the reactive state of the Settings 2FA panel.
type twoFactorState struct {
	enabled     *ui.Signal[bool]
	codesLeft   *ui.Signal[int]
	setupSecret *ui.Signal[string]
	setupURI    *ui.Signal[string]
	setupQR     *ui.Signal[*ui.SVG]
	newCodes    *ui.Signal[[]string]
	action      *ui.Signal[string] // "", "setup", "regen", "disable"
	password    *ui.Signal[string]
	code        *ui.Signal[string]
	busy        *ui.Signal[bool]
	err         *ui.Signal[string]
	notice      *ui.Signal[string]
}

func newTwoFactorState() *twoFactorState {
	return &twoFactorState{
		enabled:     ui.NewSignal(false),
		codesLeft:   ui.NewSignal(0),
		setupSecret: ui.NewSignal(""),
		setupURI:    ui.NewSignal(""),
		setupQR:     ui.NewSignal[*ui.SVG](nil),
		newCodes:    ui.NewSignalFunc([]string(nil), nil),
		action:      ui.NewSignal(""),
		password:    ui.NewSignal(""),
		code:        ui.NewSignal(""),
		busy:        ui.NewSignal(false),
		err:         ui.NewSignal(""),
		notice:      ui.NewSignal(""),
	}
}

func (a *App) resetTwoFactorState() {
	a.twoFA = newTwoFactorState()
}

func (a *App) loadTwoFactorState() {
	if !a.SignedIn.Peek() {
		return
	}

	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		st, err := a.backend.TwoFactorState(ctx)
		if err != nil {
			return
		}

		var qr *ui.SVG
		if st.Setup != nil {
			if raw, qerr := totp.QR(st.Setup.URI, 180); qerr == nil {
				qr, _ = ui.ParseSVG([]byte(raw))
			}
		}

		post(func() {
			a.twoFA.enabled.Set(st.Enabled)
			a.twoFA.codesLeft.Set(st.RecoveryCodesLeft)
			if st.Setup != nil {
				a.twoFA.setupSecret.Set(st.Setup.Secret)
				a.twoFA.setupURI.Set(st.Setup.URI)
				a.twoFA.setupQR.Set(qr)
				a.twoFA.action.Set("confirm")
			} else {
				a.twoFA.setupSecret.Set("")
				a.twoFA.setupURI.Set("")
				a.twoFA.setupQR.Set(nil)
			}
		})
	})
}

// SubmitTwoFactor finishes the second sign-in step off the UI thread.
func (a *App) SubmitTwoFactor() {
	if a.AuthBusy.Peek() {
		return
	}

	raw := a.AuthCode.Peek()
	useRecovery := a.AuthUseRecovery.Peek()

	var code, recovery string
	if useRecovery {
		recovery = raw
	} else {
		code = raw
	}

	a.AuthError.Set("")
	a.AuthBusy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		user, err := a.backend.CompleteTwoFactor(ctx, code, recovery)

		post(func() {
			a.AuthBusy.Set(false)

			if err != nil {
				if errors.Is(err, ErrTwoFactorExpired) {
					a.AuthCode.Set("")
					a.AuthUseRecovery.Set(false)
					a.AuthMode.Set(AuthSignIn)
				}

				a.AuthError.Set(a.authMessage(err))

				return
			}

			a.endSession()
			a.resetAccountState(a.defaultFormat())
			a.UserName.Set(user.Name)
			a.UserEmail.Set(user.Email)
			a.SignedIn.Set(true)
			a.loadTwoFactorState()
		})
	})
}

// CancelTwoFactorSignIn returns from the second-step prompt back to sign-in.
func (a *App) CancelTwoFactorSignIn() {
	a.backend.CancelTwoFactor()
	a.AuthCode.Set("")
	a.AuthUseRecovery.Set(false)
	a.AuthError.Set("")
	a.AuthMode.Set(AuthSignIn)
}

func (a *App) beginTwoFactorSetup() {
	if a.twoFA.busy.Peek() {
		return
	}

	password := a.twoFA.password.Peek()
	a.twoFA.err.Set("")
	a.twoFA.notice.Set("")
	a.twoFA.busy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		setup, err := a.backend.BeginTwoFactor(ctx, password)

		var qr *ui.SVG
		if err == nil {
			if raw, qerr := totp.QR(setup.URI, 180); qerr == nil {
				qr, _ = ui.ParseSVG([]byte(raw))
			}
		}

		post(func() {
			a.twoFA.busy.Set(false)
			a.twoFA.password.Set("")

			if err != nil {
				a.twoFA.err.Set(a.twoFactorError(err))
				return
			}

			a.twoFA.setupSecret.Set(setup.Secret)
			a.twoFA.setupURI.Set(setup.URI)
			a.twoFA.setupQR.Set(qr)
			a.twoFA.code.Set("")
			a.twoFA.action.Set("confirm")
		})
	})
}

func (a *App) confirmTwoFactorSetup() {
	if a.twoFA.busy.Peek() {
		return
	}

	code := a.twoFA.code.Peek()
	a.twoFA.err.Set("")
	a.twoFA.notice.Set("")
	a.twoFA.busy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		codes, err := a.backend.ConfirmTwoFactor(ctx, code)

		post(func() {
			a.twoFA.busy.Set(false)

			if err != nil {
				a.twoFA.err.Set(a.twoFactorError(err))
				return
			}

			a.twoFA.enabled.Set(true)
			a.twoFA.codesLeft.Set(len(codes))
			a.twoFA.setupSecret.Set("")
			a.twoFA.setupURI.Set("")
			a.twoFA.setupQR.Set(nil)
			a.twoFA.code.Set("")
			a.twoFA.newCodes.Set(codes)
			a.twoFA.action.Set("")
			a.twoFA.notice.Set(a.t("twofa.enabled_notice"))
		})
	})
}

func (a *App) regenerateTwoFactorCodes() {
	if a.twoFA.busy.Peek() {
		return
	}

	password, code := a.twoFA.password.Peek(), a.twoFA.code.Peek()
	a.twoFA.err.Set("")
	a.twoFA.notice.Set("")
	a.twoFA.busy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		codes, err := a.backend.RegenerateRecoveryCodes(ctx, password, code)

		post(func() {
			a.twoFA.busy.Set(false)
			a.twoFA.password.Set("")
			a.twoFA.code.Set("")

			if err != nil {
				a.twoFA.err.Set(a.twoFactorError(err))
				return
			}

			a.twoFA.codesLeft.Set(len(codes))
			a.twoFA.newCodes.Set(codes)
			a.twoFA.action.Set("")
			a.twoFA.notice.Set(a.t("twofa.codes_replaced_notice"))
		})
	})
}

func (a *App) disableTwoFactor() {
	if a.twoFA.busy.Peek() {
		return
	}

	password, code := a.twoFA.password.Peek(), a.twoFA.code.Peek()
	a.twoFA.err.Set("")
	a.twoFA.notice.Set("")
	a.twoFA.busy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		err := a.backend.DisableTwoFactor(ctx, password, code)

		post(func() {
			a.twoFA.busy.Set(false)
			a.twoFA.password.Set("")
			a.twoFA.code.Set("")

			if err != nil {
				a.twoFA.err.Set(a.twoFactorError(err))
				return
			}

			a.twoFA.enabled.Set(false)
			a.twoFA.codesLeft.Set(0)
			a.twoFA.newCodes.Set(nil)
			a.twoFA.action.Set("")
			a.twoFA.notice.Set(a.t("twofa.disabled_notice"))
		})
	})
}

func (a *App) twoFactorError(err error) string {
	switch {
	case errors.Is(err, ErrTwoFactorCode):
		return a.t("twofa.err_code")
	case errors.Is(err, ErrTwoFactorPassword):
		return a.t("twofa.err_password")
	case errors.Is(err, ErrTwoFactorThrottled):
		return a.t("twofa.err_throttled")
	case errors.Is(err, ErrTwoFactorExpired):
		return a.t("twofa.err_expired")
	default:
		return err.Error()
	}
}
