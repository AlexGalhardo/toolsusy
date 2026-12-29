package devtools

import (
	"math"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestAPasswordHasTheLengthAndTheClassesAskedFor(t *testing.T) {
	t.Parallel()

	o := PasswordOptions{Length: 24, Lower: true, Upper: true, Digits: true, Symbols: true, NoAmbiguous: true}

	for range 50 {
		p, err := GeneratePassword(o)
		if err != nil || len(p) != 24 {
			t.Fatalf("password %q, %v", p, err)
		}

		for _, class := range []string{`[a-z]`, `[A-Z]`, `\d`, `[^A-Za-z0-9]`} {
			if !regexp.MustCompile(class).MatchString(p) {
				t.Fatalf("%q has no %s", p, class)
			}
		}

		if strings.ContainsAny(p, "O0Il1|") {
			t.Fatalf("%q has a look-alike", p)
		}
	}

	if bits := EntropyBits(o); bits <= 120 {
		t.Errorf("entropy = %f", bits)
	}

	if got := Strength(int(math.Round(EntropyBits(o)))); got != "very_strong" {
		t.Errorf("strength = %s", got)
	}

	for bits, want := range map[int]string{0: "weak", 49: "weak", 50: "fair", 70: "strong", 100: "very_strong"} {
		if got := Strength(bits); got != want {
			t.Errorf("Strength(%d) = %s, want %s", bits, got, want)
		}
	}
}

func TestAPasswordNeedsAClassAndALength(t *testing.T) {
	t.Parallel()

	for _, o := range []PasswordOptions{
		{Length: 8},
		{Length: 1, Lower: true, Upper: true},
		{Length: MaxPasswordLength + 1, Lower: true},
	} {
		if p, err := GeneratePassword(o); err == nil {
			t.Errorf("%+v made %q", o, p)
		}
	}
}

func TestUUIDv7AndULIDCarryTheTimeTheyWereMade(t *testing.T) {
	t.Parallel()

	when := time.UnixMilli(1_700_000_000_123).UTC()

	v7 := NewUUIDv7(when)
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(v7) {
		t.Errorf("v7 = %s", v7)
	}

	if v4 := NewUUIDv4(); !regexp.MustCompile(
		`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(v4) {
		t.Errorf("v4 = %s", v4)
	}

	for kind, id := range map[string]string{"UUID v7": v7, "ULID": NewULID(when)} {
		got, at, ok := DecodeID(" " + id + " ")
		if !ok || got != kind || !at.Equal(when) {
			t.Errorf("DecodeID(%s) = %s %v %v", id, got, at, ok)
		}
	}

	for _, bad := range []string{"not an id", NewUUIDv4(), "81ARZ3NDEKTSV4RRFFQ69G5FAV"} {
		if _, _, ok := DecodeID(bad); ok {
			t.Errorf("DecodeID(%q) read a time", bad)
		}
	}

	first, second := NewULID(when), NewULID(when)
	if first == second || NewUUIDv4() == NewUUIDv7(when) {
		t.Error("two identifiers are equal")
	}
}

func TestISOTimeIsJavaScripts(t *testing.T) {
	t.Parallel()

	if got := ISOTime(time.UnixMilli(1_700_000_000_123)); got != "2023-11-14T22:13:20.123Z" {
		t.Errorf("ISOTime = %s", got)
	}

	if got := ISOTime(time.Date(12000, 1, 1, 0, 0, 0, 0, time.UTC)); got != "+012000-01-01T00:00:00.000Z" {
		t.Errorf("ISOTime = %s", got)
	}
}
