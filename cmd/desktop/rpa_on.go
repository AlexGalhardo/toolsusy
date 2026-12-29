//go:build rpa

package main

import (
	"sync"

	"github.com/egoist/mygo"
	// The plugin lets the QA robot (./rpa) drive the window. No other build has it.
	_ "github.com/egoist/mygo/plugins/automation"

	"github.com/AlexGalhardo/toolsusy/internal/desktopui"
)

// memorySecrets keeps the robot out of the real credential store of the user.
type memorySecrets struct {
	mu   sync.Mutex
	vals map[string][]byte
}

func secretStore() desktopui.SecretStore { return &memorySecrets{vals: map[string][]byte{}} }

func defaultActor() (string, string) { return desktopui.ActorRPA, "RPA" }

func (m *memorySecrets) Get(key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	v, ok := m.vals[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}

	return v, nil
}

func (m *memorySecrets) Set(key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.vals[key] = append([]byte(nil), value...)

	return nil
}

func (m *memorySecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.vals, key)

	return nil
}
