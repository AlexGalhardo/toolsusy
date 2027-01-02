//go:build !darwin || ios

package desktopui

// quietSystemStore has nothing to silence here: a prompt of the Secret Service
// is bounded by boundedSecrets, and Windows never asks.
func quietSystemStore() error { return nil }
