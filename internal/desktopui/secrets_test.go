package desktopui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

var errRefused = errors.New("interaction with the user is not allowed")

// brokenSecrets stands in for a credential store that refuses, or, with a
// release channel, sits behind a prompt nobody answers.
type brokenSecrets struct {
	*memorySecrets
	broken  atomic.Bool
	release chan struct{}
}

func (s *brokenSecrets) fail() error {
	if !s.broken.Load() {
		return nil
	}

	if s.release != nil {
		<-s.release
	}

	return errRefused
}

func (s *brokenSecrets) Get(key string) ([]byte, error) {
	if err := s.fail(); err != nil {
		return nil, err
	}

	return s.memorySecrets.Get(key)
}

func (s *brokenSecrets) Set(key string, value []byte) error {
	if err := s.fail(); err != nil {
		return err
	}

	return s.memorySecrets.Set(key, value)
}

func (s *brokenSecrets) Delete(key string) error {
	if err := s.fail(); err != nil {
		return err
	}

	return s.memorySecrets.Delete(key)
}

func brokenStores(t *testing.T) map[string]*brokenSecrets {
	t.Helper()

	hung := make(chan struct{})
	t.Cleanup(func() { close(hung) })

	stores := map[string]*brokenSecrets{
		"refusing":        {memorySecrets: newMemorySecrets()},
		"never answering": {memorySecrets: newMemorySecrets(), release: hung},
	}
	for _, s := range stores {
		s.broken.Store(true)
	}

	return stores
}

func TestABrokenCredentialStoreNeverStopsSigningInOrUp(t *testing.T) {
	for name, store := range brokenStores(t) {
		t.Run(name, func(t *testing.T) {
			b := openWith(t, BackendOptions{
				DataDir: dataDirFor(t), Secrets: store, SecretTimeout: 20 * time.Millisecond,
			})

			signUp(t, b, "a@example.com")

			if email, ok := restored(t, b); ok {
				t.Fatalf("restored %s without a readable token", email)
			}

			if err := b.SignOut(); err != nil {
				t.Fatal(err)
			}

			if _, err := b.SignIn(t.Context(), "a@example.com", testPassword, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTheSignUpScreenMovesOnWhenTheStoreNeverAnswers(t *testing.T) {
	store := brokenStores(t)["never answering"]
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t), Secrets: store, SecretTimeout: 20 * time.Millisecond,
	})

	a, err := NewApp(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}

	a.AuthName.Set("person")
	a.AuthEmail.Set("a@example.com")
	a.AuthPassword.Set(testPassword)
	a.AuthConfirm.Set(testPassword)
	a.AuthRemember.Set(false)
	a.SubmitAuth()
	a.background.Wait()

	if !a.SignedIn.Peek() || a.AuthBusy.Peek() {
		t.Fatalf("SignedIn = %v, AuthBusy = %v, error %q", a.SignedIn.Peek(), a.AuthBusy.Peek(), a.AuthError.Peek())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := a.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

// A token the store would not let go of must not bring its account back once
// the store can be read again.
func TestSigningOutRevokesATokenTheStoreKeeps(t *testing.T) {
	store := &brokenSecrets{memorySecrets: newMemorySecrets()}
	b := openWith(t, BackendOptions{DataDir: dataDirFor(t), Secrets: store})

	signUp(t, b, "a@example.com")
	store.broken.Store(true)

	if err := b.SignOut(); err != nil {
		t.Fatal(err)
	}

	store.broken.Store(false)
	store.only(t)

	if email, ok := restored(t, b); ok {
		t.Fatalf("signed out, then restored %s", email)
	}
}
