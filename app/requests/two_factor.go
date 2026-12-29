package requests

import "github.com/AlexGalhardo/vukem/z"

// TwoFactorSetup starts turning two-factor authentication on. The password is
// optional here because a deployment without password sign-in has none to ask
// for; app/accounts decides whether it is needed.
type TwoFactorSetup struct {
	Password string `json:"password" form:"password"`
}

// TwoFactorSetupSchema validates TwoFactorSetup.
var TwoFactorSetupSchema = z.Struct[TwoFactorSetup](z.Shape{"password": z.String().Max(256).Optional()})

// TwoFactorCode is a code from the authenticator app.
type TwoFactorCode struct {
	Code string `json:"code" form:"code"`
}

// TwoFactorCodeSchema validates TwoFactorCode.
var TwoFactorCodeSchema = z.Struct[TwoFactorCode](z.Shape{"code": z.String().Trim().Min(1).Max(16)})

// TwoFactorProof re-checks the owner before new recovery codes or turning
// two-factor authentication off. Code is an app code or a recovery code.
type TwoFactorProof struct {
	Password string `json:"password" form:"password"`
	Code     string `json:"code"     form:"code"`
}

// TwoFactorProofSchema validates TwoFactorProof.
var TwoFactorProofSchema = z.Struct[TwoFactorProof](z.Shape{
	"password": z.String().Max(256).Optional(),
	"code":     z.String().Trim().Min(1).Max(32),
})

// TwoFactorChallenge is the second step of a sign-in: a code from the app or a
// recovery code.
type TwoFactorChallenge struct {
	Code         string `json:"code"          form:"code"`
	RecoveryCode string `json:"recovery_code" form:"recovery_code"`
}

// TwoFactorChallengeSchema validates TwoFactorChallenge.
var TwoFactorChallengeSchema = z.Struct[TwoFactorChallenge](z.Shape{
	"code":          z.String().Trim().Max(16).Optional(),
	"recovery_code": z.String().Trim().Max(32).Optional(),
}).Refine(func(r TwoFactorChallenge) error {
	if r.Code == "" && r.RecoveryCode == "" {
		return z.FieldError("code", "Enter the code from your authenticator app or a backup code.")
	}

	return nil
})
