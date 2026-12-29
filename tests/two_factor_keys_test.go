package tests

import (
	"testing"

	"github.com/AlexGalhardo/vukem/vukemtest"
)

// An email and a password must not mint a key for an account that asks for a
// second factor: a key is a way in that skips it.
func TestAKeyExchangeTakesTheSecondStep(t *testing.T) {
	t.Parallel()

	a := newTwoFactorApp(t, nil)
	secret, recovery := a.enrol(t)

	exchange := func(extra map[string]any) *vukemtest.Response {
		body := map[string]any{
			"email": twoFactorEmail, "password": accountPassword,
			"device_name": "cli", "abilities": []string{"pixels:svg"},
		}
		for k, v := range extra {
			body[k] = v
		}

		return a.app.Client(t).PostJSON("/api/v1/tokens", body)
	}

	exchange(nil).AssertUnprocessable()
	exchange(map[string]any{"code": a.wrong(t, secret)}).AssertUnprocessable()
	vukemtest.AssertDatabaseCount(t, a.app, "access_tokens", 0)

	exchange(map[string]any{"code": a.code(t, secret)}).AssertCreated()
	exchange(map[string]any{"recovery_code": recovery[0]}).AssertCreated()
	exchange(map[string]any{"recovery_code": recovery[0]}).AssertUnprocessable()
	vukemtest.AssertDatabaseCount(t, a.app, "access_tokens", 2)
}
