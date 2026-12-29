//go:build !unix

package engine

import "os"

// isCPULimitSignal reports whether the process was killed by SIGXCPU.
// Non-Unix platforms do not enforce RLIMIT_CPU.
func isCPULimitSignal(*os.ProcessState) bool { return false }
