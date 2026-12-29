package account

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/inertia"
	"github.com/AlexGalhardo/vukem/web"
	"github.com/AlexGalhardo/vukem/z"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/app/requests"
)

// The second step of a sign-in. Between the password and the code the session
// holds only these keys, never the guard's: every route that needs a signed-in
// user refuses it.
const (
	pendingUserKey     = "two_factor.user"
	pendingRememberKey = "two_factor.remember"
	pendingSinceKey    = "two_factor.since"
	// The session version at the password step: a password reset or change in
	// between cancels the pending sign-in.
	pendingVersionKey = "two_factor.version"

	challengePath = "/two-factor-challenge"
)

// SignIn finishes a sign-in whose first factor (password or social provider)
// passed: every browser sign-in goes through here. With two-factor
// authentication on, nothing is signed in yet and the browser is sent to the
// second step.
func (h *Handlers) SignIn(c *web.Ctx, u models.User, remember bool) error {
	on, err := h.a.TwoFactorEnabled(c.Context(), u.ID)
	if err != nil {
		return err
	}

	if !on {
		if err := h.a.Web.Login(c, u, auth.Remember(remember)); err != nil {
			return err
		}

		return toIntended(c)
	}

	intended, _ := c.Session().Get(auth.IntendedKey).(string)

	// Ends whoever was signed in here, remember-me included, under a new
	// session id.
	if err := h.a.Web.Logout(c); err != nil {
		return err
	}

	s := c.Session()
	s.Put(pendingUserKey, u.AuthID())
	s.Put(pendingRememberKey, remember)
	s.Put(pendingSinceKey, strconv.FormatInt(h.a.Now().Unix(), 10))
	s.Put(pendingVersionKey, strconv.FormatInt(u.SessionVersion, 10))

	if intended != "" {
		s.Put(auth.IntendedKey, intended)
	}

	return c.Redirect(challengePath)
}

// ShowChallenge renders the second step: GET /two-factor-challenge.
func (h *Handlers) ShowChallenge(c *web.Ctx) error {
	if _, _, err := h.pending(c); err != nil {
		return h.expiredChallenge(c, err)
	}

	return inertia.Render(c, "Auth/TwoFactorChallenge", nil)
}

// Challenge completes the sign-in with a code from the app or a recovery code:
// POST /two-factor-challenge.
func (h *Handlers) Challenge(c *web.Ctx) error {
	u, remember, err := h.pending(c)
	if err != nil {
		return h.expiredChallenge(c, err)
	}

	in, err := web.Parse(c, requests.TwoFactorChallengeSchema)
	if err != nil {
		return err
	}

	field := "code"
	if in.Code == "" {
		field = "recovery_code"
	}

	switch err := h.a.VerifyTwoFactor(c.Context(), u.ID, in.Code, in.RecoveryCode); {
	case errors.Is(err, accounts.ErrTwoFactorNotEnabled):
		return h.expiredChallenge(c, errNoChallenge)
	case errors.Is(err, accounts.ErrTwoFactorCode):
		web.SecurityEvent(c.Request(), "auth.2fa_failed", "user_id", u.AuthID(), "stage", "challenge")

		return z.FieldError(field, h.a.T(c.Context(), "auth.two_factor.invalid_code"))
	case errors.Is(err, accounts.ErrTwoFactorThrottled):
		web.SecurityEvent(c.Request(), "auth.2fa_throttled", "user_id", u.AuthID(), "stage", "challenge")

		return z.FieldError(field, h.a.T(c.Context(), "auth.two_factor.throttled"))
	case err != nil:
		return err
	}

	forgetPending(c)

	// Regenerates the session id.
	if err := h.a.Web.Login(c, u, auth.Remember(remember)); err != nil {
		return err
	}

	return toIntended(c)
}

var errNoChallenge = errors.New("account: no pending two-factor sign-in")

// pending returns the account waiting at the second step and whether it asked
// to be remembered.
func (h *Handlers) pending(c *web.Ctx) (models.User, bool, error) {
	var none models.User

	s := c.Session()
	id, _ := s.Get(pendingUserKey).(string)
	since, _ := s.Get(pendingSinceKey).(string)
	version, _ := s.Get(pendingVersionKey).(string)
	remember, _ := s.Get(pendingRememberKey).(bool)

	at, err := strconv.ParseInt(since, 10, 64)
	if id == "" || err != nil || !h.a.TwoFactorChallengeOpen(time.Unix(at, 0)) {
		return none, false, errNoChallenge
	}

	u, err := h.a.Users.ByID(c.Context(), id)
	if errors.Is(err, auth.ErrUserNotFound) {
		return none, false, errNoChallenge
	}

	if err != nil {
		return none, false, fmt.Errorf("account: load the pending sign-in: %w", err)
	}

	if strconv.FormatInt(u.SessionVersion, 10) != version {
		return none, false, errNoChallenge
	}

	return u, remember, nil
}

func forgetPending(c *web.Ctx) {
	c.Session().Forget(pendingUserKey, pendingRememberKey, pendingSinceKey, pendingVersionKey)
}

func (h *Handlers) expiredChallenge(c *web.Ctx, err error) error {
	if !errors.Is(err, errNoChallenge) {
		return err
	}

	forgetPending(c)
	inertia.Flash(c, "status", h.a.T(c.Context(), "auth.two_factor.login_expired"))

	return c.Redirect("/login")
}

// toIntended goes to the page that asked for the sign-in.
func toIntended(c *web.Ctx) error {
	target, _ := c.Session().Pull(auth.IntendedKey).(string)

	return c.Redirect(web.SafeRedirect(c.Request(), target, "/dashboard"))
}
