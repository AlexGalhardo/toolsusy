//go:build !windows && !purego

// The Linux and macOS release builds pass -tags purego. Without that tag the
// Wails package wants GTK or WebKit headers, which `go build ./...` on a CI
// runner does not have. This file keeps that command compiling there.
package main

import (
	"fmt"
	"os"

	"github.com/AlexGalhardo/transylo/internal/desktop"
	"github.com/AlexGalhardo/transylo/internal/envvar"
)

func main() {
	base := envvar.Get(os.Getenv, envvar.URL)
	if base == "" {
		base = desktop.DefaultOrigin
	}

	name := envvar.Get(os.Getenv, envvar.Tool)
	if name == "" {
		name = "pdf-crop"
	}

	if _, err := desktop.ToolURL(base, name); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Fprintln(os.Stderr, "this desktop build needs -tags purego")
	os.Exit(1)
}
