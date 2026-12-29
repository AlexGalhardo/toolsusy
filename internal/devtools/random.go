package devtools

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// randomBytes fills b from the system's secure source.
func randomBytes(b []byte) {
	// Read never returns an error: it stops the program when it cannot read.
	_, _ = rand.Read(b)
}

// randomInt returns an unbiased integer in [0, n) from the secure source. n is
// positive and fits 32 bits.
func randomInt(n int) int {
	if n <= 0 || n > math.MaxInt32 {
		return 0
	}

	bound := uint32(n)
	// The values from here up would make the low results likelier.
	limit := math.MaxUint32 - math.MaxUint32%bound

	var b [4]byte

	for {
		randomBytes(b[:])

		if v := binary.LittleEndian.Uint32(b[:]); v < limit {
			return int(v % bound)
		}
	}
}

// MaxPasswordLength bounds a generated password.
const MaxPasswordLength = 1024

// PasswordOptions choose what a password is drawn from.
type PasswordOptions struct {
	Length  int
	Lower   bool
	Upper   bool
	Digits  bool
	Symbols bool
	// NoAmbiguous drops look-alike characters such as O, 0, l and 1.
	NoAmbiguous bool
}

func (o PasswordOptions) pools() []string {
	var out []string

	for _, set := range []struct {
		on    bool
		chars string
	}{
		{o.Lower, "abcdefghijklmnopqrstuvwxyz"},
		{o.Upper, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"},
		{o.Digits, "0123456789"},
		{o.Symbols, "!@#$%^&*()-_=+[]{};:,.?/"},
	} {
		if !set.on {
			continue
		}

		chars := set.chars
		if o.NoAmbiguous {
			chars = strings.Map(func(r rune) rune {
				if strings.ContainsRune("O0Il1|", r) {
					return -1
				}

				return r
			}, chars)
		}

		out = append(out, chars)
	}

	return out
}

// GeneratePassword draws every character from the secure source, guarantees one
// of each chosen class and shuffles.
func GeneratePassword(o PasswordOptions) (string, error) {
	classes := o.pools()

	switch {
	case len(classes) == 0:
		return "", refuse("password_classes")
	case o.Length < len(classes):
		return "", refuse("password_short")
	case o.Length > MaxPasswordLength:
		return "", refuse("password_long", strconv.Itoa(MaxPasswordLength))
	}

	all := strings.Join(classes, "")
	chars := make([]byte, 0, o.Length)

	for _, c := range classes {
		chars = append(chars, c[randomInt(len(c))])
	}

	for len(chars) < o.Length {
		chars = append(chars, all[randomInt(len(all))])
	}

	for i := len(chars) - 1; i > 0; i-- {
		j := randomInt(i + 1)
		chars[i], chars[j] = chars[j], chars[i]
	}

	return string(chars), nil
}

// EntropyBits is the size of the space the options draw from, in bits.
func EntropyBits(o PasswordOptions) float64 {
	size := len(strings.Join(o.pools(), ""))
	if size <= 1 {
		return 0
	}

	return float64(o.Length) * math.Log2(float64(size))
}

// Strength names a number of bits of entropy: "very_strong", "strong", "fair"
// or "weak".
func Strength(bits int) string {
	switch {
	case bits >= 100:
		return "very_strong"
	case bits >= 70:
		return "strong"
	case bits >= 50:
		return "fair"
	}

	return "weak"
}

func formatUUID(b [16]byte) string {
	h := hex.EncodeToString(b[:])

	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// NewUUIDv4 is a random UUID.
func NewUUIDv4() string {
	var b [16]byte

	randomBytes(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return formatUUID(b)
}

// NewUUIDv7 is a time-ordered UUID (RFC 9562): 48 bits of milliseconds then
// random.
func NewUUIDv7(now time.Time) string {
	var b [16]byte

	randomBytes(b[:])

	ms := now.UnixMilli()
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}

	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80

	return formatUUID(b)
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewULID is the time in milliseconds and 80 random bits, in Crockford Base32.
func NewULID(now time.Time) string {
	var out [26]byte

	ms := max(now.UnixMilli(), 0)
	for i := 9; i >= 0; i-- {
		out[i] = crockford[ms%32]
		ms /= 32
	}

	for i := 10; i < len(out); i++ {
		out[i] = crockford[randomInt(32)]
	}

	return string(out[:])
}

var (
	uuidV7Pattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	ulidPattern   = regexp.MustCompile(`(?i)^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)
)

// DecodeID returns the time inside a UUID v7 or a ULID, and which of the two it
// is; ok is false for anything else.
func DecodeID(id string) (kind string, at time.Time, ok bool) {
	s := jsTrim(id)

	switch {
	case uuidV7Pattern.MatchString(s):
		ms, err := strconv.ParseInt(strings.ReplaceAll(s, "-", "")[:12], 16, 64)
		if err != nil {
			return "", time.Time{}, false
		}

		return "UUID v7", time.UnixMilli(ms).UTC(), true
	case ulidPattern.MatchString(s):
		var ms int64
		for _, c := range strings.ToUpper(s[:10]) {
			ms = ms*32 + int64(strings.IndexRune(crockford, c))
		}

		return "ULID", time.UnixMilli(ms).UTC(), true
	}

	return "", time.Time{}, false
}

// ISOTime prints a time as JavaScript's toISOString does.
func ISOTime(t time.Time) string {
	t = t.UTC()

	year := fmt.Sprintf("%04d", t.Year())
	if t.Year() > 9999 || t.Year() < 0 {
		year = fmt.Sprintf("%+07d", t.Year())
	}

	return year + t.Format("-01-02T15:04:05.000Z")
}
