package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/orm"

	"github.com/AlexGalhardo/toolsusy/app/mail"
	"github.com/AlexGalhardo/toolsusy/app/models"
)

// Two-factor authentication (docs/two-factor.md). Nothing here needs a request
// or a browser session, so the web app and the desktop app share the rules.
const (
	// RecoveryCodeCount is how many single-use recovery codes an account gets.
	RecoveryCodeCount = 8
	// TwoFactorChallengeTTL is how long the second step stays open after a
	// correct password.
	TwoFactorChallengeTTL = 5 * time.Minute
	// TwoFactorMaxAttempts wrong codes or passwords are accepted per account
	// in TwoFactorAttemptWindow; after that even a right one is refused.
	TwoFactorMaxAttempts = 10
	// TwoFactorAttemptWindow is the window of TwoFactorMaxAttempts.
	TwoFactorAttemptWindow = 15 * time.Minute

	totpDigits = 6
)

// The reasons a two-factor operation is refused; match them with errors.Is.
var (
	// ErrTwoFactorRequired means a password alone is not enough to sign in.
	ErrTwoFactorRequired = errors.New("accounts: this account needs a second factor")
	// ErrTwoFactorCode is a wrong, expired or already used code.
	ErrTwoFactorCode = errors.New("accounts: wrong or already used two-factor code")
	// ErrTwoFactorPassword is a wrong password.
	ErrTwoFactorPassword = errors.New("accounts: wrong password")
	// ErrTwoFactorThrottled means the account spent its attempts.
	ErrTwoFactorThrottled = errors.New("accounts: too many two-factor attempts")
	// ErrTwoFactorEnabled means two-factor authentication is already on.
	ErrTwoFactorEnabled = errors.New("accounts: two-factor authentication is already on")
	// ErrTwoFactorNotEnabled means there is nothing to verify or confirm.
	ErrTwoFactorNotEnabled = errors.New("accounts: two-factor authentication is not on")
	// ErrTwoFactorUnverified means the address must be verified first.
	ErrTwoFactorUnverified = errors.New("accounts: verify the email address before turning 2FA on")
)

// TwoFactorSetup is what an authenticator app needs to enrol. Both fields are
// secrets: show them to the account holder only, and never log them.
type TwoFactorSetup struct {
	// Secret is the base32 key, for typing by hand.
	Secret string
	// URI is the otpauth:// URI, usually shown as a QR code.
	URI string
}

// TwoFactorState is what the settings screen shows.
type TwoFactorState struct {
	Enabled           bool
	RecoveryCodesLeft int
	// Setup is the enrolment waiting for its first code, nil when there is none.
	Setup *TwoFactorSetup
}

// TwoFactorNeedsPassword reports whether turning 2FA on or off and minting new
// recovery codes ask for the password too. With PASSWORD_AUTH off no account
// has a password it knows.
func (a *Accounts) TwoFactorNeedsPassword() bool { return a.passwords }

// TwoFactorChallengeOpen reports whether a second step started at since may
// still be answered.
func (a *Accounts) TwoFactorChallengeOpen(since time.Time) bool {
	now := a.now()

	return !since.After(now) && now.Before(since.Add(TwoFactorChallengeTTL))
}

// TwoFactorEnabled reports whether signing in as userID takes a second step.
// Callers must treat an error as "do not sign in".
func (a *Accounts) TwoFactorEnabled(ctx context.Context, userID int64) (bool, error) {
	tf, err := a.twoFactor(ctx, userID)
	if errors.Is(err, ErrTwoFactorNotEnabled) {
		return false, nil
	}

	return err == nil && tf.Enabled(), err
}

// TwoFactorState describes u's two-factor authentication.
func (a *Accounts) TwoFactorState(ctx context.Context, u models.User) (TwoFactorState, error) {
	tf, err := a.twoFactor(ctx, u.ID)
	if errors.Is(err, ErrTwoFactorNotEnabled) {
		return TwoFactorState{}, nil
	}

	if err != nil {
		return TwoFactorState{}, err
	}

	if !tf.Enabled() {
		setup := a.setupOf(u, tf.Secret.V)

		return TwoFactorState{Setup: &setup}, nil
	}

	left, err := orm.QueryOf[models.RecoveryCode](a.DB).Where("user_id", u.ID).Count(ctx)
	if err != nil {
		return TwoFactorState{}, fmt.Errorf("accounts: count the recovery codes: %w", err)
	}

	return TwoFactorState{Enabled: true, RecoveryCodesLeft: int(left)}, nil
}

// BeginTwoFactor stores a new secret waiting for ConfirmTwoFactor; sign-in does
// not change until then. password is checked when TwoFactorNeedsPassword, so a
// borrowed session cannot lock the owner out.
func (a *Accounts) BeginTwoFactor(ctx context.Context, u models.User, password string) (TwoFactorSetup, error) {
	var none TwoFactorSetup

	// Whoever signed up with another person's address must not be able to put
	// a second factor between that person and the account.
	if !a.Local && !u.EmailVerified() {
		return none, ErrTwoFactorUnverified
	}

	if err := a.checkPassword(ctx, u, password); err != nil {
		return none, err
	}

	secret, err := totp.GenerateSecret()
	if err != nil {
		return none, fmt.Errorf("accounts: generate a two-factor secret: %w", err)
	}

	err = a.DB.Tx(ctx, func(tx *database.Tx) error {
		// Only an unconfirmed secret is replaced: a confirmed one would turn
		// 2FA off without the checks of DisableTwoFactor.
		if _, err := orm.QueryOf[models.TwoFactor](tx).Where("user_id", u.ID).WhereNull("confirmed_at").
			Delete(ctx); err != nil {
			return err
		}

		on, err := orm.QueryOf[models.TwoFactor](tx).Where("user_id", u.ID).Exists(ctx)
		if err != nil {
			return err
		}

		if on {
			return ErrTwoFactorEnabled
		}

		return orm.Create(ctx, tx, &models.TwoFactor{UserID: u.ID, Secret: orm.Encrypted[string]{V: secret}})
	})
	if err != nil {
		return none, fmt.Errorf("accounts: begin two-factor setup: %w", err)
	}

	return a.setupOf(u, secret), nil
}

// ConfirmTwoFactor turns 2FA on once code proves the authenticator app works,
// and returns the recovery codes, which exist in clear only in this answer.
// Every other session and remembered sign-in ends; keepSession is the server
// session making the request ("" for none). A web caller then calls
// a.Web.RefreshSession so that session survives.
func (a *Accounts) ConfirmTwoFactor(ctx context.Context, u models.User, code, keepSession string) ([]string, error) {
	if err := a.spendAttempt(ctx, attemptSettings, u.ID); err != nil {
		return nil, err
	}

	tf, err := a.twoFactor(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	if tf.Enabled() {
		return nil, ErrTwoFactorEnabled
	}

	step, ok := a.matchCode(tf, code)
	if !ok {
		return nil, ErrTwoFactorCode
	}

	codes, hashes, err := totp.RecoveryCodes(RecoveryCodeCount)
	if err != nil {
		return nil, fmt.Errorf("accounts: generate recovery codes: %w", err)
	}

	err = a.DB.Tx(ctx, func(tx *database.Tx) error {
		// By id: a setup started meanwhile replaced the secret this code is for.
		n, err := orm.QueryOf[models.TwoFactor](tx).Where("id", tf.ID).WhereNull("confirmed_at").
			Update(ctx, orm.Set{"confirmed_at": a.now().UTC(), "last_step": step})
		if err != nil {
			return err
		}

		if n != 1 {
			return ErrTwoFactorCode
		}

		if err := replaceRecoveryCodes(ctx, tx, u.ID, hashes); err != nil {
			return err
		}

		return a.endSignIns(ctx, tx, u.ID)
	})
	if err != nil {
		return nil, fmt.Errorf("accounts: turn two-factor authentication on: %w", err)
	}

	a.forgetAttempts(ctx, attemptSettings, u.ID)
	a.endServerSessions(ctx, u.ID, keepSession)

	return codes, nil
}

// VerifyTwoFactor is the second step of a sign-in: a code of the authenticator
// app, or else a recovery code, which is spent. A nil error means it passed;
// each code passes once, however many requests carry it at the same time.
func (a *Accounts) VerifyTwoFactor(ctx context.Context, userID int64, code, recovery string) error {
	tf, err := a.twoFactor(ctx, userID)
	if err != nil {
		return err
	}

	if !tf.Enabled() {
		return ErrTwoFactorNotEnabled
	}

	if err := a.spendAttempt(ctx, attemptSignIn, userID); err != nil {
		return err
	}

	if code != "" {
		err = a.useCode(ctx, tf, code)
	} else {
		err = a.useRecoveryCode(ctx, userID, recovery)
	}

	if err != nil {
		return err
	}

	a.forgetAttempts(ctx, attemptSignIn, userID)

	return nil
}

// CheckTwoFactor guards a sign-in that has no second screen, such as an API key
// exchange: after the password it returns nil for an account without 2FA, and
// otherwise demands a code or a recovery code. The errors carry an HTTP status
// and field message as well as matching the sentinels.
func (a *Accounts) CheckTwoFactor(ctx context.Context, userID int64, code, recovery string) error {
	on, err := a.TwoFactorEnabled(ctx, userID)
	if err != nil || !on {
		return err
	}

	field := func(cause error, key string) error {
		return fmt.Errorf("%w: %w", cause, errs.NewValidation().Add("code", a.T(ctx, key)))
	}

	if code == "" && recovery == "" {
		return field(ErrTwoFactorRequired, "auth.two_factor.code_required")
	}

	err = a.VerifyTwoFactor(ctx, userID, code, recovery)

	switch {
	case errors.Is(err, ErrTwoFactorCode):
		return field(err, "auth.two_factor.invalid_code")
	case errors.Is(err, ErrTwoFactorThrottled):
		return fmt.Errorf("%w: %w", err, errs.New(http.StatusTooManyRequests, a.T(ctx, "auth.two_factor.throttled")))
	default:
		return err
	}
}

// RegenerateRecoveryCodes replaces every recovery code and returns the new ones.
// New codes are a way past the second factor, so it takes the password (when
// TwoFactorNeedsPassword) and a code.
func (a *Accounts) RegenerateRecoveryCodes(
	ctx context.Context, u models.User, password, code string,
) ([]string, error) {
	if err := a.proveOwner(ctx, u, password, code); err != nil {
		return nil, err
	}

	codes, hashes, err := totp.RecoveryCodes(RecoveryCodeCount)
	if err != nil {
		return nil, fmt.Errorf("accounts: generate recovery codes: %w", err)
	}

	if err := a.DB.Tx(ctx, func(tx *database.Tx) error {
		return replaceRecoveryCodes(ctx, tx, u.ID, hashes)
	}); err != nil {
		return nil, fmt.Errorf("accounts: replace the recovery codes: %w", err)
	}

	return codes, nil
}

// DisableTwoFactor removes the secret and the recovery codes. It takes the
// password (when TwoFactorNeedsPassword) and a code, and ends other sessions as
// ConfirmTwoFactor does.
func (a *Accounts) DisableTwoFactor(ctx context.Context, u models.User, password, code, keepSession string) error {
	if err := a.proveOwner(ctx, u, password, code); err != nil {
		return err
	}

	err := a.DB.Tx(ctx, func(tx *database.Tx) error {
		if _, err := orm.QueryOf[models.RecoveryCode](tx).Where("user_id", u.ID).Delete(ctx); err != nil {
			return err
		}

		if _, err := orm.QueryOf[models.TwoFactor](tx).Where("user_id", u.ID).Delete(ctx); err != nil {
			return err
		}

		return a.endSignIns(ctx, tx, u.ID)
	})
	if err != nil {
		return fmt.Errorf("accounts: turn two-factor authentication off: %w", err)
	}

	a.endServerSessions(ctx, u.ID, keepSession)

	return nil
}

// proveOwner is the check before a change that weakens the second factor. code
// is an authenticator code or a recovery code.
func (a *Accounts) proveOwner(ctx context.Context, u models.User, password, code string) error {
	tf, err := a.twoFactor(ctx, u.ID)
	if err != nil {
		return err
	}

	if !tf.Enabled() {
		return ErrTwoFactorNotEnabled
	}

	if err := a.checkPassword(ctx, u, password); err != nil {
		return err
	}

	if err := a.spendAttempt(ctx, attemptSettings, u.ID); err != nil {
		return err
	}

	if isAppCode(code) {
		err = a.useCode(ctx, tf, code)
	} else {
		err = a.useRecoveryCode(ctx, u.ID, code)
	}

	if err != nil {
		return err
	}

	a.forgetAttempts(ctx, attemptSettings, u.ID)

	return nil
}

// checkPassword counts the attempt before it compares, so a borrowed session
// cannot guess the password here without limit.
func (a *Accounts) checkPassword(ctx context.Context, u models.User, password string) error {
	if !a.passwords {
		return nil
	}

	if err := a.spendAttempt(ctx, attemptSettings, u.ID); err != nil {
		return err
	}

	ok, err := a.Hasher.Verify(u.Password, password)
	if err != nil {
		return fmt.Errorf("accounts: verify the password: %w", err)
	}

	if !ok {
		return ErrTwoFactorPassword
	}

	return nil
}

func (a *Accounts) twoFactor(ctx context.Context, userID int64) (models.TwoFactor, error) {
	tf, err := orm.QueryOf[models.TwoFactor](a.DB).Where("user_id", userID).First(ctx)
	if errors.Is(err, orm.ErrNotFound) {
		return tf, ErrTwoFactorNotEnabled
	}

	if err != nil {
		return tf, fmt.Errorf("accounts: read two-factor authentication: %w", err)
	}

	return tf, nil
}

func (a *Accounts) setupOf(u models.User, secret string) TwoFactorSetup {
	return TwoFactorSetup{Secret: secret, URI: totp.URI(a.issuer, u.Email, secret, totp.Options{})}
}

// matchCode checks code against the current step and one on each side, for
// clock drift, refusing steps already used. totp compares in constant time.
func (a *Accounts) matchCode(tf models.TwoFactor, code string) (int64, bool) {
	return totp.Validate(tf.Secret.V, compact(code), a.now(), tf.LastStep, totp.Options{})
}

// useCode accepts an authenticator code once: the step moves forward only if no
// other request moved it first.
func (a *Accounts) useCode(ctx context.Context, tf models.TwoFactor, code string) error {
	step, ok := a.matchCode(tf, code)
	if !ok {
		return ErrTwoFactorCode
	}

	n, err := orm.QueryOf[models.TwoFactor](a.DB).Where("id", tf.ID).Where("last_step", "<", step).
		Update(ctx, orm.Set{"last_step": step})
	if err != nil {
		return fmt.Errorf("accounts: record the used code: %w", err)
	}

	if n != 1 {
		return ErrTwoFactorCode
	}

	return nil
}

// useRecoveryCode spends a recovery code: the DELETE that removes the row is
// the only one that passes.
func (a *Accounts) useRecoveryCode(ctx context.Context, userID int64, code string) error {
	n, err := orm.QueryOf[models.RecoveryCode](a.DB).
		Where("user_id", userID).
		Where("hash", totp.HashRecoveryCode(code)).
		Delete(ctx)
	if err != nil {
		return fmt.Errorf("accounts: spend a recovery code: %w", err)
	}

	if n != 1 {
		return ErrTwoFactorCode
	}

	return nil
}

func replaceRecoveryCodes(ctx context.Context, tx database.Executor, userID int64, hashes []string) error {
	if _, err := orm.QueryOf[models.RecoveryCode](tx).Where("user_id", userID).Delete(ctx); err != nil {
		return err
	}

	for _, h := range hashes {
		if err := orm.Create(ctx, tx, &models.RecoveryCode{UserID: userID, Hash: h}); err != nil {
			return err
		}
	}

	return nil
}

// endServerSessions deletes the other server-side sessions after a change that
// already committed. The version bump of endSignIns is what ends them, so a
// failure here is logged and never hides the outcome (or the one-time codes).
func (a *Accounts) endServerSessions(ctx context.Context, userID int64, keep string) {
	if err := a.revokeServerSessions(ctx, userID, keep); err != nil {
		a.log.ErrorContext(ctx, "two-factor: could not delete the other sessions", "user_id", userID, "err", err)
	}
}

// The attempt budgets are separate, so guesses on the settings screen of a
// borrowed session do not close the owner's sign-in.
const (
	attemptSignIn   = "sign-in"
	attemptSettings = "settings"
)

func attemptKey(stage string, userID int64) string {
	return "two-factor:" + stage + ":" + strconv.FormatInt(userID, 10)
}

// spendAttempt counts one attempt before it is judged, so concurrent guesses
// cannot slip past the limit. It uses the app cache, which every Accounts of a
// process shares (and every server, with a shared CACHE_STORE). A cache that
// cannot answer refuses.
func (a *Accounts) spendAttempt(ctx context.Context, stage string, userID int64) error {
	c, err := a.cache()
	if err != nil {
		return fmt.Errorf("accounts: count the two-factor attempt: %w", err)
	}

	n, err := c.Increment(ctx, attemptKey(stage, userID), 1, TwoFactorAttemptWindow)
	if err != nil {
		return fmt.Errorf("accounts: count the two-factor attempt: %w", err)
	}

	if n <= TwoFactorMaxAttempts {
		return nil
	}

	// Once per window: the first attempt over the limit at the second step
	// means somebody has the password.
	if stage == attemptSignIn && n == TwoFactorMaxAttempts+1 {
		a.warnAboutGuessing(ctx, userID)
	}

	return ErrTwoFactorThrottled
}

func (a *Accounts) forgetAttempts(ctx context.Context, stage string, userID int64) {
	c, err := a.cache()
	if err == nil {
		err = c.Forget(ctx, attemptKey(stage, userID))
	}

	if err != nil {
		a.log.ErrorContext(ctx, "two-factor: could not reset the attempt count", "user_id", userID, "err", err)
	}
}

func (a *Accounts) warnAboutGuessing(ctx context.Context, userID int64) {
	// A computer running in local mode sends no email.
	if a.Local {
		return
	}

	u, err := orm.QueryOf[models.User](a.DB).Find(ctx, userID)
	if err == nil {
		err = a.Mailer.SendLater(ctx, mail.TwoFactorThrottled{
			User: u, ResetLink: a.URL + "/forgot-password",
			Subject: a.T(ctx, "auth.two_factor.throttled_subject"),
		})
	}

	if err != nil {
		a.log.ErrorContext(ctx, "two-factor: could not warn the account owner", "user_id", userID, "err", err)
	}
}

// compact drops the spaces authenticator apps show in the middle of a code.
func compact(code string) string { return strings.ReplaceAll(strings.TrimSpace(code), " ", "") }

// isAppCode tells an authenticator code from a recovery code.
func isAppCode(code string) bool {
	c := compact(code)

	return len(c) == totpDigits && strings.Trim(c, "0123456789") == ""
}
