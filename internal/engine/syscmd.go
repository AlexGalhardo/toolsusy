package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// SysTool is a closed allowlist of host operating-system diagnostic binaries.
// Using an enum guarantees no user-controlled binary path can ever reach exec.
type SysTool string

// Allowlisted host operating-system diagnostic binaries.
const (
	SysPing           SysTool = "ping"
	SysTracert        SysTool = "tracert"
	SysTraceroute     SysTool = "traceroute"
	SysNetsh          SysTool = "netsh"
	SysNetstat        SysTool = "netstat"
	SysTasklist       SysTool = "tasklist"
	SysPowerShell     SysTool = "powershell"
	SysNMCLI          SysTool = "nmcli"
	SysSS             SysTool = "ss"
	SysNetworkSetup   SysTool = "networksetup"
	SysIPConfig       SysTool = "ipconfig"
	SysSecurity       SysTool = "security"
	SysLsof           SysTool = "lsof"
	SysSysctl         SysTool = "sysctl"
	SysSystemProfiler SysTool = "system_profiler"
	SysDF             SysTool = "df"
	SysUname          SysTool = "uname"
	SysVMStat         SysTool = "vm_stat"
)

const (
	defaultSysCmdTimeout = 15 * time.Second
	maxSysCmdBytes       = 2 << 20
)

// ErrUnsupportedSysTool is returned when a caller passes an unknown SysTool value.
var ErrUnsupportedSysTool = errors.New("engine: unsupported system utility")

// RunSysCommand invokes one allowlisted host OS utility under a bounded timeout
// and output cap, without shell interpolation.
func RunSysCommand(ctx context.Context, tool SysTool, args ...string) (string, string, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultSysCmdTimeout)
		defer cancel()
	}

	cmd, err := buildSysCmd(ctx, tool, args...)
	if err != nil {
		return "", "", err
	}

	var stdout, stderr limitedBuffer
	stdout.limit = maxSysCmdBytes
	stderr.limit = maxSysCmdBytes
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	detach(cmd)

	runErr := cmd.Run()
	return stdout.String(), stderr.String(), runErr
}

func buildSysCmd(ctx context.Context, tool SysTool, args ...string) (*exec.Cmd, error) {
	switch tool {
	case SysPing:
		return exec.CommandContext(ctx, "ping", args...), nil
	case SysTracert:
		return exec.CommandContext(ctx, "tracert", args...), nil
	case SysTraceroute:
		return exec.CommandContext(ctx, "traceroute", args...), nil
	case SysNetsh:
		return exec.CommandContext(ctx, "netsh", args...), nil
	case SysNetstat:
		return exec.CommandContext(ctx, "netstat", args...), nil
	case SysTasklist:
		return exec.CommandContext(ctx, "tasklist", args...), nil
	case SysPowerShell:
		return exec.CommandContext(ctx, "powershell", args...), nil
	case SysNMCLI:
		return exec.CommandContext(ctx, "nmcli", args...), nil
	case SysSS:
		return exec.CommandContext(ctx, "ss", args...), nil
	case SysNetworkSetup:
		return exec.CommandContext(ctx, "networksetup", args...), nil
	case SysIPConfig:
		return exec.CommandContext(ctx, "ipconfig", args...), nil
	case SysSecurity:
		return exec.CommandContext(ctx, "security", args...), nil
	case SysLsof:
		return exec.CommandContext(ctx, "lsof", args...), nil
	case SysSysctl:
		return exec.CommandContext(ctx, "sysctl", args...), nil
	case SysSystemProfiler:
		return exec.CommandContext(ctx, "system_profiler", args...), nil
	case SysDF:
		return exec.CommandContext(ctx, "df", args...), nil
	case SysUname:
		return exec.CommandContext(ctx, "uname", args...), nil
	case SysVMStat:
		return exec.CommandContext(ctx, "vm_stat", args...), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedSysTool, string(tool))
	}
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.buf.Write(p[:remaining])
		return len(p), nil
	}
	_, _ = b.buf.Write(p)
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	return b.buf.String()
}
