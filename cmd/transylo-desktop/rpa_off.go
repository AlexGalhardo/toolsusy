//go:build !rpa

package main

import "github.com/AlexGalhardo/transylo/internal/desktopui"

func secretStore() desktopui.SecretStore { return desktopui.SystemSecrets{} }
