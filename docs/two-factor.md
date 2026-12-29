# Two-factor authentication

TOTP codes from any authenticator app, with single-use backup codes. It is off until the account
holder turns it on at `/account/two-factor` (web) or **Settings → Two-factor authentication**
(native desktop app, which renders a native SVG QR code and recovery codes). The rules live in
`app/accounts/twofactor.go`, which needs no HTTP, so the web app and the desktop app share them.

## Storage

- `two_factor_secrets`: the secret, encrypted with `APP_KEY`; when it was confirmed; the time step
  of the last accepted code.
- `two_factor_recovery_codes`: one row per unused backup code, holding its SHA-256 hash only.

Both tables are additive. An account with no row signs in as before.

## Rules

- Turning it on takes the password and a verified email address, then a first valid code. The eight
  backup codes are shown once.
- A code is valid one 30-second step either side of now, and each step is accepted once. A backup
  code is deleted when used. Of two simultaneous requests with the same code, one passes.
- After the password or Google sign-in, the session is only pending for 5 minutes. It reaches
  nothing that needs a signed-in user. "Remember me" is granted after the second step, under a new
  session id.
- A password reset or change keeps 2FA on and cancels a pending second step.
- Turning it on or off signs out every other session and remembered sign-in.
- New backup codes and turning it off take the password and an app or backup code.
- With `PASSWORD_AUTH=off` nobody has a password, so only the code is asked.
- Each account gets 10 attempts per 15 minutes at the second step (and 10 more on the settings
  page), counted in the app cache; each client address gets 20 requests per minute. The first
  refused sign-in attempt emails the account holder.

## API keys and linked programs

- Keys already issued keep working: they are separate credentials with their own revoke button.
- A new key from the web, or an approval of a device link (the Telegram bot), needs a session that
  passed both steps.
- A key exchange with email and password must also send `code` or `recovery_code`
  (`Accounts.CheckTwoFactor`).

## Sign-in without a browser session

`Accounts.CheckTwoFactor(ctx, userID, code, recoveryCode)` is the whole second step: nil for an
account without 2FA, `ErrTwoFactorRequired` when no code was given.

## Lost authenticator and backup codes

There is no self-service way back, by design: a password reset does not remove 2FA. Whoever
operates the installation deletes the account's rows from both tables after checking who is asking.
