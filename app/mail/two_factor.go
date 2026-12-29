package mail

import (
	"cmp"

	"github.com/AlexGalhardo/vukem/mail"

	"github.com/AlexGalhardo/toolsusy/app/models"
)

// TwoFactorThrottled warns that somebody got past the password of an account
// and kept guessing its second step.
type TwoFactorThrottled struct {
	User      models.User
	ResetLink string
	Subject   string
}

// Envelope implements mail.Mailable.
func (m TwoFactorThrottled) Envelope() mail.Envelope {
	return mail.Envelope{
		To:      []string{m.User.Email},
		Subject: cmp.Or(m.Subject, "Too many wrong sign-in codes on your account"),
	}
}

// Content implements mail.Mailable.
func (m TwoFactorThrottled) Content() mail.Content { return mail.View("mail/two_factor_throttled", m) }
