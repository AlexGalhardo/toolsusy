//go:build !rpa

package main

import "github.com/AlexGalhardo/toolsusy/internal/desktopui"

func secretStore() desktopui.SecretStore { return desktopui.SystemSecrets{} }
