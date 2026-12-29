package models

import "github.com/AlexGalhardo/vukem/orm"

// TwoFactor is the authenticator app of an account. It is its own model so the
// secret never reaches User, its JSON or a page that shows it.
type TwoFactor struct {
	orm.Model

	UserID int64 `json:"-"`
	// Secret is encrypted with APP_KEY at rest.
	Secret      orm.Encrypted[string] `json:"-"`
	ConfirmedAt orm.NullTime          `json:"-"`
	// LastStep is the time step of the last accepted code.
	LastStep int64 `json:"-"`
}

// Table maps TwoFactor to its table.
func (TwoFactor) Table() string { return "two_factor_secrets" }

// Enabled reports whether a first code confirmed the authenticator app.
func (t TwoFactor) Enabled() bool { return t.ConfirmedAt.Valid }

// RecoveryCode is one unused single-use code, kept as its hash only.
type RecoveryCode struct {
	orm.Model

	UserID int64  `json:"-"`
	Hash   string `json:"-"`
}

// Table maps RecoveryCode to its table.
func (RecoveryCode) Table() string { return "two_factor_recovery_codes" }
