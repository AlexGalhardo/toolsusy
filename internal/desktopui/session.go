package desktopui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/ratelimit"
	"github.com/AlexGalhardo/vukem/web"
	"github.com/egoist/mygo"

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/app/requests"
)

// rememberFor is how long a remembered sign-in lasts without use, as in the web
// app.
const rememberFor = 30 * 24 * time.Hour

var (
	// ErrBadCredentials never says whether the email or the password was wrong.
	ErrBadCredentials = errors.New("desktopui: wrong email or password")
	// ErrAccountExists is a sign-up with an email that already has an account.
	ErrAccountExists = errors.New("desktopui: an account with that email exists")
	// ErrSignedOut is a change to account data with nobody signed in.
	ErrSignedOut = errors.New("desktopui: nobody is signed in")
)

// ThrottledError is a sign-in refused because of too many attempts.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("desktopui: too many sign-in attempts, retry in %s", e.RetryAfter)
}

// SecretStore keeps the remembered sign-in out of every file of the data
// directory. Get reports a missing key with an error. A store that fails or
// never answers only costs the remembered sign-in, never the session.
type SecretStore interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

// SystemSecrets is the system's credential store: Keychain, Secret Service or
// Windows Credential Manager.
type SystemSecrets struct{}

const secretService = "Toolsusy"

// Get implements SecretStore.
func (SystemSecrets) Get(key string) ([]byte, error) {
	if err := quietSystemStore(); err != nil {
		return nil, err
	}

	return mygo.Secrets.Service(secretService).Get(key)
}

// Set implements SecretStore.
func (SystemSecrets) Set(key string, value []byte) error {
	if err := quietSystemStore(); err != nil {
		return err
	}

	return mygo.Secrets.Service(secretService).Set(key, value)
}

// Delete implements SecretStore.
func (SystemSecrets) Delete(key string) error {
	if err := quietSystemStore(); err != nil {
		return err
	}

	err := mygo.Secrets.Service(secretService).Delete(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil
	}

	return err
}

// rememberKey names this data directory's secret, so two directories never
// share or overwrite one.
func (b *Backend) rememberKey() string {
	sum := sha256.Sum256([]byte(b.dataDir))

	return "remember-" + hex.EncodeToString(sum[:8])
}

// remember stores a new single-use token for u through vukem's RememberStore,
// which binds it to the account's session version and clears it on password
// reset and revocation.
func (b *Backend) remember(ctx context.Context, u models.User) error {
	if b.secrets == nil {
		return errors.New("desktopui: no credential store to remember the sign-in in")
	}

	raw, err := b.remembers.Issue(ctx, u, rememberFor)
	if err != nil {
		return fmt.Errorf("desktopui: store the remember token: %w", err)
	}

	if err := b.secrets.Set(b.rememberKey(), []byte(raw)); err != nil {
		return errors.Join(fmt.Errorf("desktopui: keep the remember token: %w", err), b.remembers.Revoke(ctx, raw))
	}

	return nil
}

// ForgetSignIn revokes every remembered sign-in of this data directory. It
// does not read the credential store first: what is there may belong to another
// build, which the system does not let this one read, and a token that cannot be
// read must still stop working.
func (b *Backend) ForgetSignIn(ctx context.Context) error {
	if _, err := b.accounts.DB.ExecContext(ctx, "DELETE FROM remember_tokens"); err != nil {
		return fmt.Errorf("desktopui: revoke the remembered sign-in: %w", err)
	}

	b.dropSecret(ctx)

	return nil
}

// dropSecret removes the stored token, which is already revoked, if the store
// allows it.
func (b *Backend) dropSecret(ctx context.Context) {
	if b.secrets == nil {
		return
	}

	if err := b.secrets.Delete(b.rememberKey()); err != nil {
		slog.WarnContext(ctx, "desktopui: the credential store kept a revoked sign-in", "err", err)
	}
}

// RestoredUser signs the remembered account back in. The token works once: a
// new one replaces it.
func (b *Backend) RestoredUser(ctx context.Context) (models.User, bool, error) {
	if b.secrets == nil {
		return models.User{}, false, nil
	}

	raw, err := b.secrets.Get(b.rememberKey())
	if err != nil {
		slog.DebugContext(ctx, "desktopui: no remembered sign-in", "err", err)

		return models.User{}, false, nil
	}

	var user models.User

	_, err = b.remembers.RedeemWithVersion(ctx, string(raw), func(ctx context.Context, userID string) (int64, error) {
		u, qerr := orm.QueryOf[models.User](b.accounts.DB).Where("id", userID).First(ctx)
		if qerr != nil {
			return 0, qerr
		}

		user = u

		return u.SessionVersion, nil
	})
	if errors.Is(err, auth.ErrInvalidToken) {
		b.dropSecret(ctx)

		return models.User{}, false, nil
	}

	if err != nil {
		return models.User{}, false, fmt.Errorf("desktopui: restore the remembered user: %w", err)
	}

	if err := b.remember(ctx, user); err != nil {
		slog.WarnContext(ctx, "desktopui: the next start will ask for the password", "err", err)
	}

	b.setUser(user.ID)

	return user, true, nil
}

// discardResponse satisfies the request context the framework's guard takes.
// Checking credentials writes nothing to it.
type discardResponse struct{}

func (discardResponse) Header() http.Header         { return http.Header{} }
func (discardResponse) Write(p []byte) (int, error) { return len(p), nil }
func (discardResponse) WriteHeader(int)             {}

// spendAttempt counts a sign-in attempt against the web app's two limits: per
// client, of which a desktop has one, and per account.
func (b *Backend) spendAttempt(ctx context.Context, email string) error {
	for _, limit := range []struct {
		limiter ratelimit.Limiter
		key     string
	}{
		{b.loginClient, "login:" + email + ":desktop"},
		{b.loginAccount, "login-account:" + email},
	} {
		result, err := limit.limiter.Allow(ctx, limit.key)
		if err != nil {
			return fmt.Errorf("desktopui: count the sign-in attempt: %w", err)
		}

		if !result.Allowed {
			return &ThrottledError{RetryAfter: result.RetryAfter}
		}
	}

	return nil
}

// SignIn checks the credentials with the web app's guard, which takes the same
// time for an unknown email, under the same attempt limits.
func (b *Backend) SignIn(ctx context.Context, email, password string, remember bool) (models.User, error) {
	in := requests.Login{Email: strings.ToLower(strings.TrimSpace(email)), Password: password, Remember: remember}

	if err := requests.LoginSchema.Check(in); err != nil {
		return models.User{}, errors.New(formatAuthError(err))
	}

	if err := b.spendAttempt(ctx, in.Email); err != nil {
		return models.User{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1/login", http.NoBody)
	if err != nil {
		return models.User{}, fmt.Errorf("desktopui: sign in: %w", err)
	}

	user, err := b.accounts.Web.Validate(
		web.NewCtx(discardResponse{}, req, nil),
		map[string]string{"email": in.Email, "password": in.Password},
	)
	if _, refused := errors.AsType[*errs.ValidationError](err); refused {
		return models.User{}, ErrBadCredentials
	}

	if err != nil {
		return models.User{}, fmt.Errorf("desktopui: sign in: %w", err)
	}

	on, err := b.accounts.TwoFactorEnabled(ctx, user.ID)
	if err != nil {
		return models.User{}, fmt.Errorf("desktopui: sign in: %w", err)
	}

	if on {
		b.mu.Lock()
		b.pending2FA = &pendingTwoFactor{user: user, remember: remember, since: b.now()}
		b.mu.Unlock()

		return models.User{}, ErrTwoFactorRequired
	}

	b.CancelTwoFactor()

	return user, b.startSession(ctx, user, remember)
}

// startSession makes u the signed-in account. Whatever was remembered before is
// revoked first, so a later start can never restore somebody else.
func (b *Backend) startSession(ctx context.Context, u models.User, remember bool) error {
	if err := b.ForgetSignIn(ctx); err != nil {
		return err
	}

	b.setUser(u.ID)

	if remember {
		// Without a credential store the sign-in still works; only the next
		// start asks for the password again.
		if err := b.remember(ctx, u); err != nil {
			slog.WarnContext(ctx, "desktopui: the next start will ask for the password", "err", err)
		}
	}

	return nil
}

// SignOut ends the session and revokes the remembered sign-in.
func (b *Backend) SignOut() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	b.CancelTwoFactor()
	b.setUser(0)

	return b.ForgetSignIn(ctx)
}

func (b *Backend) setUser(id int64) {
	b.mu.Lock()
	b.user = id
	b.mu.Unlock()
}
