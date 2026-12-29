package errorreport

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

const (
	credentialFileName = "telemetry_token"
	sealedPrefix       = "sealed:v1:"
)

// ErrEmptyToken is returned when saving a blank GitHub token.
var ErrEmptyToken = errors.New("errorreport: token must not be empty")

// ErrInvalidToken is returned when a token contains disallowed control characters.
var ErrInvalidToken = errors.New("errorreport: token contains invalid characters")

// ErrNoToken is returned when an operation requires a configured GitHub token
// and none is stored.
var ErrNoToken = errors.New("errorreport: no github token configured")

// Sealer encrypts and decrypts secret bytes persisted on disk.
// Callers in server mode may wrap app.Crypt; desktop mode may pass nil so the
// token file relies on 0600 filesystem permissions.
type Sealer interface {
	Seal(plaintext []byte) ([]byte, error)
	Unseal(ciphertext []byte) ([]byte, error)
}

// TokenStore persists an optional fine-grained GitHub personal access token
// in <DataDir>/telemetry_token (0600) and never exposes raw token material to
// JSON serialization or UI DTOs.
type TokenStore struct {
	mu      sync.RWMutex
	dataDir string
	sealer  Sealer
}

// NewTokenStore creates a TokenStore storing its credential file under dataDir.
func NewTokenStore(dataDir string, sealer Sealer) (*TokenStore, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("errorreport: dataDir must not be empty")
	}
	if err := os.MkdirAll(dataDir, dataDirPerm); err != nil {
		return nil, fmt.Errorf("errorreport: create data dir: %w", err)
	}
	return &TokenStore{
		dataDir: dataDir,
		sealer:  sealer,
	}, nil
}

// SaveToken validates and atomically writes token to <DataDir>/telemetry_token
// with 0600 permissions, sealing it first if a Sealer was configured.
func (ts *TokenStore) SaveToken(token string) error {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return ErrEmptyToken
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return ErrInvalidToken
	}

	payload := []byte(trimmed)
	if ts.sealer != nil {
		sealed, err := ts.sealer.Seal(payload)
		if err != nil {
			return fmt.Errorf("errorreport: seal token: %w", err)
		}
		encoded := base64.StdEncoding.EncodeToString(sealed)
		payload = []byte(sealedPrefix + encoded)
	}

	ts.mu.Lock()
	defer ts.mu.Unlock()

	return writeFileAtomic(ts.dataDir, credentialFileName, payload)
}

// DeleteToken removes the stored GitHub token file if it exists.
func (ts *TokenStore) DeleteToken() error {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	err := removeFileInDir(ts.dataDir, credentialFileName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("errorreport: delete token: %w", err)
	}
	return nil
}

// HasToken reports whether a non-empty GitHub token is currently stored.
func (ts *TokenStore) HasToken() bool {
	tok, err := ts.loadToken()
	return err == nil && tok != ""
}

// MarshalJSON serializes only whether a token is configured, never the raw
// token value.
func (ts *TokenStore) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		HasToken bool `json:"has_token"`
	}{
		HasToken: ts.HasToken(),
	})
}

func (ts *TokenStore) loadToken() (string, error) {
	ts.mu.RLock()
	defer ts.mu.RUnlock()

	raw, err := readFileInDir(ts.dataDir, credentialFileName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNoToken
		}
		return "", fmt.Errorf("errorreport: read token: %w", err)
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", ErrNoToken
	}

	if after, ok := bytes.CutPrefix(raw, []byte(sealedPrefix)); ok {
		if ts.sealer == nil {
			return "", errors.New("errorreport: sealed token requires a sealer")
		}
		decoded, err := base64.StdEncoding.DecodeString(string(after))
		if err != nil {
			return "", fmt.Errorf("errorreport: decode sealed token: %w", err)
		}
		plain, err := ts.sealer.Unseal(decoded)
		if err != nil {
			return "", fmt.Errorf("errorreport: unseal token: %w", err)
		}
		tok := strings.TrimSpace(string(plain))
		if tok == "" {
			return "", ErrNoToken
		}
		return tok, nil
	}

	return string(raw), nil
}
