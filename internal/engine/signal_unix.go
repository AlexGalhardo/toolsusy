//go:build unix

package engine

import (
	"os"
	"syscall"
)

// isCPULimitSignal reports whether the process was killed by SIGXCPU, which
// the kernel delivers when a program exhausts RLIMIT_CPU.
func isCPULimitSignal(state *os.ProcessState) bool {
	if state == nil {
		return false
	}

	ws, ok := state.Sys().(syscall.WaitStatus)
	if !ok {
		return false
	}

	return ws.Signaled() && ws.Signal() == syscall.SIGXCPU
}
