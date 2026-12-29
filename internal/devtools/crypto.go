package devtools

import (
	"context"
	"crypto/hmac"
	"crypto/md5"  //nolint:gosec // G501: a checksum the person asked for; nothing is protected by it
	"crypto/sha1" //nolint:gosec // G505: a checksum the person asked for; nothing is protected by it
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"strings"
	"unicode/utf8"
)

// Algorithms are the digests of the hash tool, in the order it shows them.
var Algorithms = []string{"MD5", "SHA-1", "SHA-256", "SHA-384", "SHA-512"}

var constructors = map[string]func() hash.Hash{
	// MD5 and SHA-1 are broken for security and still what many downloads
	// publish; the screen says so.
	"MD5":     md5.New,
	"SHA-1":   sha1.New,
	"SHA-256": sha256.New,
	"SHA-384": sha512.New384,
	"SHA-512": sha512.New,
}

// Digest is one algorithm's result.
type Digest struct {
	Algorithm string
	Sum       []byte
}

// Hex is the digest as lower-case hexadecimal.
func (d Digest) Hex() string { return hex.EncodeToString(d.Sum) }

// Base64 is the digest as standard Base64.
func (d Digest) Base64() string { return base64.StdEncoding.EncodeToString(d.Sum) }

type contextReader struct {
	ctx context.Context // lives for one io.Copy, which takes no context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}

	return c.r.Read(p)
}

// Hash reads r once and returns every algorithm's digest of it, or its HMAC
// when a key is given. It reads in pieces, so a file of any size works, and
// stops when ctx is cancelled.
func Hash(ctx context.Context, r io.Reader, key []byte) ([]Digest, error) {
	hashes := make([]hash.Hash, len(Algorithms))
	writers := make([]io.Writer, len(Algorithms))

	for i, name := range Algorithms {
		if len(key) > 0 {
			hashes[i] = hmac.New(constructors[name], key)
		} else {
			hashes[i] = constructors[name]()
		}

		writers[i] = hashes[i]
	}

	if _, err := io.Copy(io.MultiWriter(writers...), contextReader{ctx: ctx, r: r}); err != nil {
		return nil, fmt.Errorf("devtools: hash: %w", err)
	}

	out := make([]Digest, len(Algorithms))
	for i, name := range Algorithms {
		out[i] = Digest{Algorithm: name, Sum: hashes[i].Sum(nil)}
	}

	return out, nil
}

// EncodeBase64 writes bytes as Base64; urlSafe uses the URL alphabet without
// padding.
func EncodeBase64(data []byte, urlSafe bool) string {
	if urlSafe {
		return base64.RawURLEncoding.EncodeToString(data)
	}

	return base64.StdEncoding.EncodeToString(data)
}

// DecodeBase64 reads either alphabet, with or without padding and whitespace,
// accepting what the browser's atob accepts.
func DecodeBase64(text string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch {
		case jsSpace(r):
			return -1
		case r == '-':
			return '+'
		case r == '_':
			return '/'
		}

		return r
	}, text)

	if rest := len(clean) % 4; rest != 0 {
		clean += strings.Repeat("=", 4-rest)
	}

	if len(clean)%4 == 0 {
		clean = strings.TrimSuffix(strings.TrimSuffix(clean, "="), "=")
	}

	out, err := base64.RawStdEncoding.DecodeString(clean)
	if err != nil {
		return nil, refuse("base64")
	}

	return out, nil
}

// DecodeBase64Text is DecodeBase64 for UTF-8 text. A leading byte order mark is
// dropped, as the browser drops it.
func DecodeBase64Text(text string) (string, error) {
	out, err := DecodeBase64(text)
	if err != nil {
		return "", err
	}

	if !utf8.Valid(out) {
		return "", refuse("base64")
	}

	return strings.TrimPrefix(string(out), "\uFEFF"), nil
}
