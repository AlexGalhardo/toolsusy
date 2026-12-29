package errorreport_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

type xorSealer struct {
	key byte
}

func (s xorSealer) Seal(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ s.key
	}
	return out, nil
}

func (s xorSealer) Unseal(cipher []byte) ([]byte, error) {
	return s.Seal(cipher)
}

func TestTokenStorePlainLifecycleAndNoJSONLeak(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ts, err := errorreport.NewTokenStore(dir, nil)
	if err != nil {
		t.Fatalf("NewTokenStore: %v", err)
	}

	if ts.HasToken() {
		t.Fatal("HasToken() = true initially, want false")
	}

	if err := ts.SaveToken("   "); !errors.Is(err, errorreport.ErrEmptyToken) {
		t.Fatalf("SaveToken blank err = %v, want ErrEmptyToken", err)
	}
	if err := ts.SaveToken("github_pat_abc\r\nInjected: yes"); !errors.Is(err, errorreport.ErrInvalidToken) {
		t.Fatalf("SaveToken newline err = %v, want ErrInvalidToken", err)
	}

	secret := "github_pat_11TESTVALUE_0123456789abcdef"
	if err := ts.SaveToken(" " + secret + "\t"); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}
	if !ts.HasToken() {
		t.Fatal("HasToken() = false after SaveToken, want true")
	}

	// TokenStore must serialize only has_token and never raw token material.
	encoded, err := json.Marshal(ts)
	if err != nil {
		t.Fatalf("json.Marshal(TokenStore): %v", err)
	}
	if string(encoded) != `{"has_token":true}` {
		t.Fatalf("TokenStore JSON = %s, want {\"has_token\":true}", string(encoded))
	}
	if bytes.Contains(encoded, []byte(secret)) || bytes.Contains(encoded, []byte("github_pat_")) {
		t.Fatalf("TokenStore JSON leaked token: %s", string(encoded))
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "telemetry_token"))
		if err != nil {
			t.Fatalf("stat token file: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("token file perm = %o, want 0600", perm)
		}
	}

	if err := ts.DeleteToken(); err != nil {
		t.Fatalf("DeleteToken: %v", err)
	}
	if ts.HasToken() {
		t.Fatal("HasToken() = true after DeleteToken, want false")
	}
	// Deleting again is idempotent.
	if err := ts.DeleteToken(); err != nil {
		t.Fatalf("second DeleteToken: %v", err)
	}
}

func TestTokenStoreWithSealer(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	sealer := xorSealer{key: 0x5A}
	ts, err := errorreport.NewTokenStore(dir, sealer)
	if err != nil {
		t.Fatalf("NewTokenStore: %v", err)
	}

	secret := "github_pat_sealed_secret_value_999"
	if err := ts.SaveToken(secret); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "telemetry_token"))
	if err != nil {
		t.Fatalf("read token file: %v", err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("sealed token file contained plaintext secret: %s", string(raw))
	}
	if !strings.HasPrefix(string(raw), "sealed:v1:") {
		t.Fatalf("sealed token file missing prefix: %s", string(raw))
	}
	if !ts.HasToken() {
		t.Fatal("HasToken() = false for valid sealed token")
	}

	// Opening without a sealer cannot decrypt the sealed token.
	unsealedStore, err := errorreport.NewTokenStore(dir, nil)
	if err != nil {
		t.Fatalf("NewTokenStore nil sealer: %v", err)
	}
	if unsealedStore.HasToken() {
		t.Fatal("HasToken() should be false when sealed token cannot be unsealed")
	}
}
