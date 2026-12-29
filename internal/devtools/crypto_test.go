package devtools

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func hexOf(t *testing.T, algorithm, key, data string) string {
	t.Helper()

	sums, err := Hash(context.Background(), strings.NewReader(data), []byte(key))
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range sums {
		if s.Algorithm == algorithm {
			return s.Hex()
		}
	}

	t.Fatalf("no %s", algorithm)

	return ""
}

func TestDigestsMatchKnownVectors(t *testing.T) {
	t.Parallel()

	const fox = "The quick brown fox jumps over the lazy dog"

	for _, tc := range []struct{ algorithm, key, data, want string }{
		{"MD5", "", "", "d41d8cd98f00b204e9800998ecf8427e"},
		{"MD5", "", "abc", "900150983cd24fb0d6963f7d28e17f72"},
		{"MD5", "", strings.Repeat("1234567890", 8), "57edf4a22be3c955ac49da2e2107b67a"},
		{"SHA-1", "", "abc", "a9993e364706816aba3e25717850c26c9cd0d89d"},
		{"SHA-256", "", "abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"SHA-256", "key", fox, "f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8"},
		{"MD5", "key", fox, "80070713463e7749b90c2dc24911e275"},
	} {
		if got := hexOf(t, tc.algorithm, tc.key, tc.data); got != tc.want {
			t.Errorf("%s(%q, key %q) = %s, want %s", tc.algorithm, tc.data, tc.key, got, tc.want)
		}
	}

	sums, err := Hash(context.Background(), strings.NewReader("abc"), nil)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, s := range sums {
		names = append(names, s.Algorithm)
	}

	if !slices.Equal(names, Algorithms) || sums[0].Base64() != "kAFQmDzST7DWlj99KOF/cg==" {
		t.Errorf("names = %v, base64 = %s", names, sums[0].Base64())
	}
}

func TestACancelledHashStops(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := Hash(ctx, strings.NewReader("abc"), nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want cancelled", err)
	}
}

func TestBase64RoundTripsBytesAndReadsTheURLSafeForm(t *testing.T) {
	t.Parallel()

	raw := []byte{0xfb, 0xff, 0xfe, 0x00}
	if got := EncodeBase64(raw, false); got != "+//+AA==" {
		t.Errorf("standard = %s", got)
	}

	if got := EncodeBase64(raw, true); got != "-__-AA" {
		t.Errorf("url safe = %s", got)
	}

	// What atob accepts: missing padding, whitespace and spare trailing bits.
	for _, in := range []string{"-__-AA", "+//+AA==", " +//+\n AA== ", "+//+AB=="} {
		got, err := DecodeBase64(in)
		if err != nil || !slices.Equal(got, raw) {
			t.Errorf("DecodeBase64(%q) = %v, %v", in, got, err)
		}
	}

	for _, bad := range []string{"Q", "Q===", "QQ==QQ==", "a*b=", "QUJD="} {
		if got, err := DecodeBase64(bad); err == nil {
			t.Errorf("DecodeBase64(%q) = %q, want an error", bad, got)
		}
	}

	if got, err := DecodeBase64Text("77u/b2zDoQ=="); err != nil || got != "olá" {
		t.Errorf("text = %q, %v", got, err)
	}

	if _, err := DecodeBase64Text("/w=="); err == nil {
		t.Error("bytes that are not UTF-8 were accepted")
	}
}
