package devtools

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"time"
)

// JWT is a token's two JSON parts and the dates of its claims. Nothing in it is
// verified.
type JWT struct {
	Header           any
	Payload          any
	SignaturePresent bool
	ExpiresAt        *time.Time
	IssuedAt         *time.Time
	NotBefore        *time.Time
}

var bearer = regexp.MustCompile(`(?i)^Bearer[\s\x{a0}]+`)

// maxDateMillis is the furthest date JavaScript holds.
const maxDateMillis = 8.64e15

func jwtPart(part string) (any, error) {
	raw, err := DecodeBase64(part)
	if err != nil {
		return nil, refuse("jwt_part")
	}

	value, err := parseDocument(strings.TrimPrefix(strings.ToValidUTF8(string(raw), "\uFFFD"), "\uFEFF"))
	if err != nil {
		return nil, refuse("jwt_part")
	}

	return value, nil
}

// DecodeJWT reads a token's header and payload. It never checks the signature.
func DecodeJWT(token string) (JWT, error) {
	if err := CheckSize(token); err != nil {
		return JWT{}, err
	}

	parts := strings.Split(bearer.ReplaceAllString(jsTrim(token), ""), ".")
	if len(parts) != 3 {
		return JWT{}, refuse("jwt_parts")
	}

	header, err := jwtPart(parts[0])
	if err != nil {
		return JWT{}, err
	}

	payload, err := jwtPart(parts[1])
	if err != nil {
		return JWT{}, err
	}

	claims, _ := payload.(*Object)
	date := func(claim string) *time.Time {
		n, ok := claims.value(claim).(json.Number)
		if !ok {
			return nil
		}

		ms := math.Trunc(float(n) * 1000)
		if math.Abs(ms) > maxDateMillis {
			return nil
		}

		at := time.UnixMilli(int64(ms)).UTC()

		return &at
	}

	return JWT{
		Header:           header,
		Payload:          payload,
		SignaturePresent: parts[2] != "",
		ExpiresAt:        date("exp"),
		IssuedAt:         date("iat"),
		NotBefore:        date("nbf"),
	}, nil
}
