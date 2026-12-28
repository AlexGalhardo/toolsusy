package desktop

import (
	"errors"
	"math"
	"syscall"
)

// processAlive reports whether pid is a running process. Opening it is not
// enough on Windows: an exited process can be opened for as long as any other
// program holds a handle to it, so the handle is asked whether it has ended.
func processAlive(pid int) bool {
	if pid <= 0 || int64(pid) > math.MaxUint32 {
		return false
	}

	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		// A process of another user exists but cannot be opened.
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}

	defer func() { _ = syscall.CloseHandle(h) }()

	state, err := syscall.WaitForSingleObject(h, 0)

	return err == nil && state == syscall.WAIT_TIMEOUT
}
