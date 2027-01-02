//go:build darwin && !ios

package desktopui

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// This asks the framework about its own setting and touches no keychain.
func TestTheKeychainMayNotShowDialogs(t *testing.T) {
	if err := quietSystemStore(); err != nil {
		t.Fatal(err)
	}

	lib, err := purego.Dlopen(securityFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}

	get, err := purego.Dlsym(lib, "SecKeychainGetUserInteractionAllowed")
	if err != nil {
		t.Fatal(err)
	}

	allowed := byte(1)
	if r, _, _ := purego.SyscallN(get, uintptr(unsafe.Pointer(&allowed))); r != 0 {
		t.Fatalf("SecKeychainGetUserInteractionAllowed = %d", r)
	}

	if allowed != 0 {
		t.Fatal("the keychain may still ask the user for a password")
	}
}
