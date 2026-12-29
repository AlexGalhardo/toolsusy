package devtools

import (
	"encoding/base64"
	"testing"
)

func b64u(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func TestAJWTIsDecodedWithoutBeingVerified(t *testing.T) {
	t.Parallel()

	token := b64u(`{"alg":"HS256"}`) + "." + b64u(`{"sub":"1","exp":1700000000}`) + ".sig"

	jwt, err := DecodeJWT("  Bearer " + token + "\n")
	if err != nil {
		t.Fatal(err)
	}

	if got := Stringify(jwt.Header, 0); got != `{"alg":"HS256"}` || !jwt.SignaturePresent {
		t.Errorf("header = %s, signature = %v", got, jwt.SignaturePresent)
	}

	if jwt.ExpiresAt == nil || jwt.ExpiresAt.UnixMilli() != 1_700_000_000_000 || jwt.IssuedAt != nil {
		t.Errorf("exp = %v, iat = %v", jwt.ExpiresAt, jwt.IssuedAt)
	}

	for _, bad := range []string{"a.b", "a.b.c", b64u("{") + "." + b64u("{}") + ".s", ""} {
		if _, err := DecodeJWT(bad); err == nil {
			t.Errorf("DecodeJWT(%q) accepted it", bad)
		}
	}
}

func TestAJWTPayloadShowsItsNumbersAsWritten(t *testing.T) {
	t.Parallel()

	const payload = `{"n":12345678901234567890,"p":1.10,"z":-0.0,"exp":2e9,"nbf":1e300,"iat":"yesterday"}`

	jwt, err := DecodeJWT(b64u(`{"alg":"none"}`) + "." + b64u(payload) + ".")
	if err != nil {
		t.Fatal(err)
	}

	if got := Stringify(jwt.Payload, 0); got != payload || jwt.SignaturePresent {
		t.Errorf("payload = %s, signature = %v", got, jwt.SignaturePresent)
	}

	// A date no calendar holds is left out instead of shown wrong.
	if jwt.ExpiresAt == nil || jwt.ExpiresAt.UnixMilli() != 2e12 || jwt.NotBefore != nil || jwt.IssuedAt != nil {
		t.Errorf("exp = %v, nbf = %v, iat = %v", jwt.ExpiresAt, jwt.NotBefore, jwt.IssuedAt)
	}
}
