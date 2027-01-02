package desktopui

import (
	"errors"
	"sync/atomic"
	"time"
)

const defaultSecretTimeout = 5 * time.Second

var errSecretStoreTimeout = errors.New("desktopui: the credential store did not answer in time")

// boundedSecrets gives up on a credential store that sits behind a prompt nobody
// answers, such as a locked keyring. While the abandoned call is still waiting,
// later calls fail at once instead of queueing behind it.
type boundedSecrets struct {
	store   SecretStore
	timeout time.Duration
	stuck   atomic.Bool
}

func newBoundedSecrets(store SecretStore, timeout time.Duration) *boundedSecrets {
	if timeout <= 0 {
		timeout = defaultSecretTimeout
	}

	return &boundedSecrets{store: store, timeout: timeout}
}

// Get implements SecretStore.
func (s *boundedSecrets) Get(key string) ([]byte, error) {
	return s.call(func() ([]byte, error) { return s.store.Get(key) })
}

// Set implements SecretStore.
func (s *boundedSecrets) Set(key string, value []byte) error {
	_, err := s.call(func() ([]byte, error) { return nil, s.store.Set(key, value) })

	return err
}

// Delete implements SecretStore.
func (s *boundedSecrets) Delete(key string) error {
	_, err := s.call(func() ([]byte, error) { return nil, s.store.Delete(key) })

	return err
}

func (s *boundedSecrets) call(fn func() ([]byte, error)) ([]byte, error) {
	if s.stuck.Load() {
		return nil, errSecretStoreTimeout
	}

	type result struct {
		value []byte
		err   error
	}

	done := make(chan result, 1)

	go func() {
		value, err := fn()
		done <- result{value, err}
	}()

	timer := time.NewTimer(s.timeout)
	defer timer.Stop()

	select {
	case r := <-done:
		return r.value, r.err
	case <-timer.C:
		s.stuck.Store(true)

		go func() {
			<-done
			s.stuck.Store(false)
		}()

		return nil, errSecretStoreTimeout
	}
}
