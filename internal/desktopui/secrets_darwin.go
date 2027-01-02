//go:build darwin && !ios

package desktopui

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

const securityFramework = "/System/Library/Frameworks/Security.framework/Security"

// quietSystemStore forbids the Keychain from showing dialogs to this process.
// An ad hoc signed build is identified by its code hash, so the items of the
// previous version belong to "another app" and reading one would ask for the
// keychain password. Refused calls fail instead, and the app asks for the
// Toolsusy password.
var quietSystemStore = sync.OnceValue(func() error {
	lib, err := purego.Dlopen(securityFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return fmt.Errorf("desktopui: load the Security framework: %w", err)
	}

	set, err := purego.Dlsym(lib, "SecKeychainSetUserInteractionAllowed")
	if err != nil {
		return fmt.Errorf("desktopui: silence the keychain: %w", err)
	}

	// An OSStatus is the low 32 bits of the register, and zero is success.
	if r, _, _ := purego.SyscallN(set, 0); uint32(r) != 0 {
		return fmt.Errorf("desktopui: silence the keychain: OSStatus %#x", uint32(r))
	}

	return nil
})
