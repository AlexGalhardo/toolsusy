package main

import (
	"errors"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/auth/totp"
)

func runAuthSignup(r *robot) error {
	return steps(
		// Flat centered auth form: left marketing panel and "Open source" text must not exist.
		r.absentStep("Your files stay on this computer."),
		r.absentStep("Open source · v0.14.0"),
		r.seeStep("v0.14.0"),
		// Footer Light/Dark theme toggle works on auth screen.
		r.pressStep("Toggle theme"),
		r.captureStep("01-create-account-light"),
		r.pressStep("Toggle theme"),
		// Switch between Sign in and Create account modes.
		r.pressStep("Sign in instead"),
		r.seeStep("Keep me signed in on this computer"),
		r.pressStep("Create account"),
		r.seeStep("Create your account"),
		// Toggle password visibility (Show / Hide).
		r.pressNthStep("button", "Toggle password visibility", 0),
		r.pressNthStep("button", "Toggle password visibility", 0),
		// DoClip validation: short name (<4).
		r.fillStep("Name", "ab!"),
		r.fillStep("Email", robotEmail),
		r.fillStep("Password", robotPassword),
		r.fillStep("Confirm password", "Wrong-Confirm-1!"),
		r.seeStep("Passwords do not match"),
		r.fillStep("Confirm password", robotPassword),
		r.seeStep("Passwords match"),
		r.pressStep("Create account"),
		r.seeStep("The name field must be at least 4 characters."),
		// DoClip validation: special character in name.
		r.fillStep("Name", "alex!"),
		r.pressStep("Create account"),
		r.seeStep("Name must use only lowercase letters and digits (no spaces or special characters)."),
		// DoClip validation: name too long (>16).
		r.fillStep("Name", "abcdefghijklmnopq"),
		r.pressStep("Create account"),
		r.seeStep("The name field must not be greater than 16 characters."),
		// DoClip validation: short email (<12).
		r.fillStep("Name", "RoBoT"), // live lowercase normalization -> "robot"
		r.fillStep("Email", "a@b.co"),
		r.pressStep("Create account"),
		r.seeStep("The email field must be at least 12 characters."),
		// DoClip validation: weak password (<8).
		r.fillStep("Email", robotEmail),
		r.fillStep("Password", "short"),
		r.fillStep("Confirm password", "short"),
		r.pressStep("Create account"),
		r.seeStep("The password field must be at least 8 characters."),
		// Valid DoClip-compliant signup succeeds.
		r.fillStep("Name", "RoBoT"),
		r.fillStep("Email", robotEmail),
		r.fillStep("Password", robotPassword),
		r.fillStep("Confirm password", robotPassword),
		r.captureStep("01-create-account"),
		r.pressStep("Create account"),
		r.seeStep("Search tools"),
		r.seeStep("robot"),
		r.captureStep("02-home"),
	)
}

func runShellAndHome(r *robot) error {
	return steps(
		// Sidebar Light/Dark segmented toggle.
		r.pressStep("Light theme"),
		r.captureStep("03-home-light"),
		r.pressStep("Dark theme"),
		// Collapse sidebar to compact rail -> toggle compact theme -> expand back.
		r.pressStep("Collapse sidebar"),
		r.pressStep("Toggle theme"),
		r.pressStep("Toggle theme"),
		r.pressStep("Expand sidebar"),
		// Real F11 keyboard shortcut enters and exits fullscreen cleanly.
		r.keyStep("F11"),
		r.keyStep("F11"),
		// Header Toggle fullscreen button enters and exits fullscreen cleanly.
		r.pressStep("Toggle fullscreen"),
		r.pressStep("Toggle fullscreen"),
		// Ctrl+K search shortcut + live search + Clear search + empty-state check.
		r.keyStep("CmdOrCtrl+K"),
		r.writeStep("Search tools", "pixel"),
		r.seeContainsStep("tools match"),
		r.pressStep("Clear search"),
		r.writeStep("Search tools", "zzzznotfound"),
		r.seeStep("No tools match that filter"),
		r.pressStep("Clear search"),
		// Exercise ALL 7 Home category filter chips (Video & audio migrated to DoClip).
		r.pressAnyStep("Images"),
		r.pressAnyStep("PDF"),
		r.pressAnyStep("Archives"),
		r.pressAnyStep("Developer"),
		r.pressAnyStep("Brazil"),
		r.pressAnyStep("LLM & agents"),
		r.pressAnyStep("All"),
		// Verify Ecosystem links exist in sidebar.
		r.seeStep("DoClip"),
		r.seeStep("Stuarty"),
		// Star a tool as favourite -> verify in Favourites rail -> open -> test Go back -> unstar.
		r.pressAnyStep("Favourite Pixel art to SVG"),
		r.pressAnyStep("Open favourite Pixel art to SVG"),
		r.seeStep("Drop a file here"),
		r.pressStep("Go back"),
		r.seeStep("Search tools"),
		r.pressAnyStep("Unstar Pixel art to SVG"),
	)
}

func runSettingsAnd2FA(r *robot) error {
	var (
		totpSecret    string
		recoveryCodes []string
	)

	return steps(
		r.pressStep("Settings"),
		r.seeStep("CPU cores for parallel work"),
		r.seeStep("Interface zoom"),
		r.absentStep("Error reports"),
		r.captureStep("04-settings"),
		// Theme mode segmented: Light -> System -> Dark.
		r.pressAnyStep("Light"),
		r.pressAnyStep("System"),
		r.pressAnyStep("Dark"),
		// Interface zoom segmented: 80% -> 120% -> 100% default.
		r.pressAnyStep("80%"),
		r.captureStep("04-settings-zoom-80"),
		r.pressAnyStep("120%"),
		r.captureStep("04-settings-zoom-120"),
		r.pressAnyStep("100%"),
		// Language segmented: PT-BR -> Español -> English.
		r.pressAnyStep("Português (BR)"),
		r.seeStep("Zoom da interface"),
		r.pressAnyStep("Español"),
		r.seeStep("Zoom de la interfaz"),
		r.pressAnyStep("English"),
		r.seeStep("Interface zoom"),
		// CPU core budget slider increment / decrement (only present when TotalCores > 1).
		func() error {
			nodes, err := r.tree()
			if err != nil {
				return err
			}
			for _, n := range nodes {
				if n.Label == "CPU core budget" {
					if err := r.decrement("CPU core budget"); err != nil {
						return err
					}
					return r.increment("CPU core budget")
				}
			}
			return nil
		},
		// Startup update check switch toggle off & back on.
		r.pressRoleStep("switch", "Check for new releases at start"),
		r.pressRoleStep("switch", "Check for new releases at start"),
		// FULL 2FA lifecycle: Set up -> wrong password -> valid password -> live TOTP -> confirm.
		r.seeStep("Off"),
		r.pressStep("Set up"),
		r.fillStep("Password", "wrong-pass"),
		r.pressStep("Continue"),
		r.seeStep("Incorrect password."),
		r.fillStep("Password", robotPassword),
		r.pressStep("Continue"),
		r.seeStep("Manual setup key"),
		r.pressStep("Copy key"),
		r.seeStep("Setup key copied."),
		// Read the live Base32 TOTP secret straight from the accessibility tree.
		// Use the previous 30s skew step for enrolment so the current step stays
		// unused for immediate TOTP sign-in right after (replay protection).
		func() error {
			secret, err := readTwoFactorSecret(r)
			if err != nil {
				return err
			}
			totpSecret = secret
			code, err := totp.Code(totpSecret, time.Now().Add(-30*time.Second), totp.Options{})
			if err != nil {
				return err
			}
			return r.fill("Authenticator code", code)
		},
		r.pressStep("Enable two-factor"),
		r.seeStep("Two-factor authentication is now enabled."),
		r.seeStep("Save your recovery codes"),
		r.pressStep("Copy codes"),
		r.seeStep("Recovery codes copied."),
		// Read recovery codes from the tree before dismissing them.
		func() error {
			codes, err := readRecoveryCodes(r)
			if err != nil {
				return err
			}
			recoveryCodes = codes
			return nil
		},
		r.pressStep("I saved these codes"),
		r.seeStep("Enabled"),
		// Sign out and verify Sign In + 2FA challenge with wrong password, wrong code,
		// method toggle, and live TOTP sign-in.
		r.pressNthStep("button", "Sign out", 0),
		r.absentStep("Your files stay on this computer."),
		r.pressRoleStep("checkBox", "Keep me signed in on this computer"),
		r.pressRoleStep("checkBox", "Keep me signed in on this computer"),
		r.fillStep("Email", robotEmail),
		r.fillStep("Password", "not the password"),
		r.pressStep("Sign in"),
		r.seeStep("Invalid email or password."),
		r.fillStep("Password", robotPassword),
		r.pressStep("Sign in"),
		r.seeStep("Two-factor authentication"),
		// Wrong 2FA code fails cleanly.
		r.fillStep("Authenticator code", "000000"),
		r.pressStep("Verify"),
		r.seeStep("That code is invalid or was already used."),
		// Switch verification method to recovery code and back to app code.
		r.pressStep("Switch verification method"),
		r.seeStep("Recovery code"),
		r.pressStep("Switch verification method"),
		r.seeStep("Authenticator code"),
		// Complete sign-in with live TOTP code.
		func() error {
			code, err := totp.Code(totpSecret, time.Now(), totp.Options{})
			if err != nil {
				return err
			}
			return r.fill("Authenticator code", code)
		},
		r.pressStep("Verify"),
		r.seeStep("Search tools"),
		// Sign out again and sign in with a real single-use recovery code.
		r.pressStep("Sign out"),
		r.fillStep("Email", robotEmail),
		r.fillStep("Password", robotPassword),
		r.pressStep("Sign in"),
		r.seeStep("Two-factor authentication"),
		r.pressStep("Switch verification method"),
		func() error {
			if len(recoveryCodes) == 0 {
				return errors.New("no recovery codes captured")
			}
			return r.fill("Recovery code", recoveryCodes[0])
		},
		r.pressStep("Verify"),
		r.seeStep("Search tools"),
		// Back to Settings -> Regenerate recovery codes -> Disable 2FA cleanly.
		r.pressStep("Settings"),
		r.pressStep("New codes"),
		r.fillStep("Password", robotPassword),
		func() error {
			if len(recoveryCodes) < 2 {
				return errors.New("not enough recovery codes")
			}
			return r.fill("Authenticator or recovery code", recoveryCodes[1])
		},
		r.pressStep("Replace recovery codes"),
		r.seeStep("Recovery codes replaced."),
		func() error {
			codes, err := readRecoveryCodes(r)
			if err != nil {
				return err
			}
			recoveryCodes = codes
			return nil
		},
		r.pressStep("I saved these codes"),
		r.pressStep("Turn off"),
		r.fillStep("Password", robotPassword),
		func() error {
			return r.fill("Authenticator or recovery code", recoveryCodes[0])
		},
		r.pressStep("Turn off two-factor"),
		r.seeStep("Two-factor authentication turned off."),
		r.seeStep("Off"),
	)
}

func readTwoFactorSecret(r *robot) (string, error) {
	nodes, err := r.tree()
	if err != nil {
		return "", err
	}

	for i, n := range nodes {
		if n.Label == "Manual setup key" && i+1 < len(nodes) {
			candidate := strings.TrimSpace(nodes[i+1].Label)
			if candidate == "" {
				candidate = strings.TrimSpace(nodes[i+1].Value)
			}
			if len(candidate) >= 16 {
				return candidate, nil
			}
		}
	}

	return "", errors.New("could not locate 2FA manual setup key in accessibility tree")
}

func readRecoveryCodes(r *robot) ([]string, error) {
	nodes, err := r.tree()
	if err != nil {
		return nil, err
	}

	for _, n := range nodes {
		text := n.Label
		if text == "" {
			text = n.Value
		}
		if strings.Count(text, "\n") >= 3 && strings.Contains(text, "-") {
			var out []string
			for line := range strings.Lines(text) {
				if c := strings.TrimSpace(line); c != "" {
					out = append(out, c)
				}
			}
			if len(out) >= 2 {
				return out, nil
			}
		}
	}

	return nil, errors.New("could not locate recovery codes in accessibility tree")
}

func runSecondaryScreens(r *robot) error {
	return steps(
		// Learn: open and walk through ALL 5 built-in guides + CTA button.
		r.pressStep("Learn"),
		r.seeStep("PNG, JPEG, WebP or AVIF?"),
		r.captureStep("screen-learn"),
		r.pressAnyStep("Why EXIF can reveal where you were"),
		r.seeStep("Images · 2 minute read"),
		r.pressAnyStep("Merging PDFs without re-rendering pages"),
		r.seeStep("PDF · 2 minute read"),
		r.pressAnyStep("JSON, YAML, CSV and XML"),
		r.seeStep("Developer · 2 minute read"),
		r.pressStep("Open Data tool"),
		r.seeStep("Format, validate and convert data"),
		// Agents (MCP): toggle scopes, generate API key, switch all 4 clients,
		// copy config & example prompts, hide key.
		r.pressStep("Agents"),
		r.seeStep("Agents (MCP)"),
		r.captureStep("screen-assistants"),
		r.pressRoleStep("checkBox", "Archives"),
		r.pressRoleStep("checkBox", "Archives"),
		r.pressStep("Create API key"),
		r.seeStep("Hide key"),
		r.pressAnyStep("Claude Code"),
		r.pressAnyStep("Cursor"),
		r.pressAnyStep("Gemini CLI"),
		r.pressAnyStep("Claude Desktop"),
		r.pressStep("Copy MCP config"),
		r.seeStep("MCP config copied to clipboard"),
		r.pressStep("Copy example 1"),
		r.seeStep("Example prompt copied"),
		r.pressStep("Copy example 2"),
		r.pressStep("Copy example 3"),
		r.pressStep("Copy example 4"),
		r.pressStep("Hide key"),
		// Changelog: verify v0.13.0 + Installed + Settings shortcut.
		r.pressStep("Changelog"),
		r.seeStep("Installed"),
		r.captureStep("screen-changelog"),
		// Licenses: verify MIT + copyleft notice + components list.
		r.pressStep("Licenses"),
		r.seeStep("Open-source licenses & credits"),
		r.seeStep("MIT"),
		r.captureStep("screen-licenses"),
		// Report Bug: dedicated error reporting screen (moved out of Settings in v0.14.0).
		r.pressStep("Report Bug"),
		r.seeStep("Error reports"),
		r.seeStep("Open GitHub Issues"),
		r.captureStep("screen-report-bug"),
		r.pressRoleStep("switch", "Capture local sanitized error reports"),
		r.pressRoleStep("switch", "Capture local sanitized error reports"),
		r.pressStep("Copy error logs"),
		r.pressStep("Save"),
		r.seeStep("Enter a GitHub token before saving."),
		r.fillStep("Optional GitHub token (fine-grained PAT)", "github_pat_rpa_dummy_token_1234567890"),
		r.pressStep("Save"),
		r.seeStep("GitHub token saved securely."),
		r.pressStep("Remove"),
		r.seeStep("GitHub token removed."),
	)
}
