package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// printFileOS invokes the operating system's native print action for path.
// The file path is passed through an environment variable so no untrusted
// filename characters are ever interpolated into a command string.
func printFileOS(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	if _, err := os.Stat(abs); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.CommandContext(
			ctx,
			"powershell.exe",
			"-NoProfile",
			"-NonInteractive",
			"-Command",
			`Start-Process -FilePath $env:TOOLSUSY_PRINT_FILE -Verb Print`,
		)
	case "darwin", "linux":
		cmd = exec.CommandContext(ctx, "sh", "-c", `lp -- "$TOOLSUSY_PRINT_FILE"`)
	default:
		return fmt.Errorf("printing is not supported on %s", runtime.GOOS)
	}

	cmd.Env = append(os.Environ(), "TOOLSUSY_PRINT_FILE="+abs)

	return cmd.Run()
}
