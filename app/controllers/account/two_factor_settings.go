package account

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/auth/totp"
	"github.com/AlexGalhardo/vukem/inertia"
	"github.com/AlexGalhardo/vukem/web"
	"github.com/AlexGalhardo/vukem/z"

	"github.com/AlexGalhardo/transylo/app/accounts"
	"github.com/AlexGalhardo/transylo/app/models"
	"github.com/AlexGalhardo/transylo/app/requests"
)

const (
	twoFactorPath = "/account/two-factor"
	// recoveryCodesFlash is page.flash, not a prop: a prop stays in the history
	// entry and the back button would show the codes again.
	recoveryCodesFlash = "recovery_codes"
	qrSize             = 220
)

// setupView is the enrolment waiting for its first code.
type setupView struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
	// QR is an SVG data: URL drawn by this server, shown with <img>.
	QR string `json:"qr"`
}

// TwoFactor renders the two-factor settings: GET /account/two-factor.
func (h *Handlers) TwoFactor(c *web.Ctx) error {
	u, err := auth.User[models.User](c, "web")
	if err != nil {
		return err
	}

	state, err := h.a.TwoFactorState(c.Context(), u)
	if err != nil {
		return err
	}

	var setup *setupView

	if state.Setup != nil {
		svg, err := totp.QR(state.Setup.URI, qrSize)
		if err != nil {
			return fmt.Errorf("account: draw the two-factor QR code: %w", err)
		}

		setup = &setupView{
			Secret: state.Setup.Secret,
			URI:    state.Setup.URI,
			QR:     "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)),
		}
	}

	// The page can carry the secret or the flashed recovery codes.
	c.Writer().Header().Set("Cache-Control", "no-store")

	return inertia.Render(c, "Account/TwoFactor", inertia.Props{
		"enabled":             state.Enabled,
		"recovery_codes_left": state.RecoveryCodesLeft,
		"setup":               setup,
		"password_required":   h.a.TwoFactorNeedsPassword(),
		"verified":            h.a.Local || u.EmailVerified(),
	})
}

// BeginTwoFactor creates the secret to scan: POST /account/two-factor.
func (h *Handlers) BeginTwoFactor(c *web.Ctx) error {
	u, err := auth.User[models.User](c, "web")
	if err != nil {
		return err
	}

	in, err := web.Parse(c, requests.TwoFactorSetupSchema)
	if err != nil {
		return err
	}

	if _, err := h.a.BeginTwoFactor(c.Context(), u, in.Password); err != nil {
		return h.twoFactorError(c, u, "setup", err)
	}

	return c.Redirect(twoFactorPath)
}

// ConfirmTwoFactor turns 2FA on with a first code and shows the recovery codes
// once: POST /account/two-factor/confirm.
func (h *Handlers) ConfirmTwoFactor(c *web.Ctx) error {
	u, err := auth.User[models.User](c, "web")
	if err != nil {
		return err
	}

	in, err := web.Parse(c, requests.TwoFactorCodeSchema)
	if err != nil {
		return err
	}

	codes, err := h.a.ConfirmTwoFactor(c.Context(), u, in.Code, c.Session().ID())
	if err != nil {
		return h.twoFactorError(c, u, "confirm", err)
	}

	h.keepSession(c, u)
	inertia.Flash(c, recoveryCodesFlash, codes)
	inertia.Flash(c, "status", h.a.T(c.Context(), "auth.two_factor.enabled"))

	return c.Redirect(twoFactorPath)
}

// RegenerateRecoveryCodes replaces the recovery codes:
// POST /account/two-factor/recovery-codes.
func (h *Handlers) RegenerateRecoveryCodes(c *web.Ctx) error {
	u, err := auth.User[models.User](c, "web")
	if err != nil {
		return err
	}

	in, err := web.Parse(c, requests.TwoFactorProofSchema)
	if err != nil {
		return err
	}

	codes, err := h.a.RegenerateRecoveryCodes(c.Context(), u, in.Password, in.Code)
	if err != nil {
		return h.twoFactorError(c, u, "recovery_codes", err)
	}

	inertia.Flash(c, recoveryCodesFlash, codes)
	inertia.Flash(c, "status", h.a.T(c.Context(), "auth.two_factor.regenerated"))

	return c.Redirect(twoFactorPath)
}

// DisableTwoFactor turns 2FA off: POST /account/two-factor/disable.
func (h *Handlers) DisableTwoFactor(c *web.Ctx) error {
	u, err := auth.User[models.User](c, "web")
	if err != nil {
		return err
	}

	in, err := web.Parse(c, requests.TwoFactorProofSchema)
	if err != nil {
		return err
	}

	if err := h.a.DisableTwoFactor(c.Context(), u, in.Password, in.Code, c.Session().ID()); err != nil {
		return h.twoFactorError(c, u, "disable", err)
	}

	h.keepSession(c, u)
	inertia.Flash(c, "status", h.a.T(c.Context(), "auth.two_factor.disabled"))

	return c.Redirect(twoFactorPath)
}

// keepSession keeps the browser that made the change signed in, under a new id:
// the version bump that ended the other sessions would end this one too. The
// change is already saved, so a failure is logged and only costs a sign-in.
func (h *Handlers) keepSession(c *web.Ctx, u models.User) {
	c.Session().Regenerate()

	if err := h.a.Web.RefreshSession(c); err != nil {
		web.SecurityEvent(c.Request(), "session.refresh_failed", "user_id", u.AuthID(), "err", err.Error())
	}
}

// twoFactorError turns a refusal of app/accounts into the field error of the
// form that posted.
func (h *Handlers) twoFactorError(c *web.Ctx, u models.User, stage string, err error) error {
	field, key := "code", ""

	switch {
	case errors.Is(err, accounts.ErrTwoFactorCode):
		key = "auth.two_factor.invalid_code"
	case errors.Is(err, accounts.ErrTwoFactorPassword):
		field, key = "password", "auth.two_factor.wrong_password"
	case errors.Is(err, accounts.ErrTwoFactorThrottled):
		key = "auth.two_factor.throttled"
		// The setup form has no code field.
		if stage == "setup" {
			field = "password"
		}
	case errors.Is(err, accounts.ErrTwoFactorUnverified):
		field, key = "password", "auth.two_factor.unverified"
	case errors.Is(err, accounts.ErrTwoFactorEnabled):
		key = "auth.two_factor.already_enabled"
	case errors.Is(err, accounts.ErrTwoFactorNotEnabled):
		key = "auth.two_factor.not_enabled"
	default:
		return err
	}

	web.SecurityEvent(c.Request(), "auth.2fa_failed", "user_id", u.AuthID(), "stage", stage)

	return z.FieldError(field, h.a.T(c.Context(), key))
}
