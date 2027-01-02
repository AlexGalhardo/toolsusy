package desktopui

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/wifipass"
)

func TestTheWiFiScreenReadsAPassphraseOnlyWhenAsked(t *testing.T) {
	f := newToolFixture(t, nil)

	var asked atomic.Int32

	f.app.dev.wifi.inspect = func(context.Context) (wifipass.Result, error) {
		return wifipass.Result{
			OS:        "darwin",
			Connected: &wifipass.Network{SSIDHidden: true, Security: "WPA2"},
			Profiles:  []wifipass.Profile{{SSID: "Home"}},
			Warnings:  []string{"one probe failed"},
		}, nil
	}
	f.app.dev.wifi.password = func(_ context.Context, ssid string) (string, string, error) {
		asked.Add(1)

		if ssid != "Home" {
			return "", "", wifipass.ErrPasswordNotFound
		}

		return "WPA", "s3cret-pass", nil
	}

	f.app.OpenTool("wifi-password")
	f.see(t, "Click Inspect local Wi-Fi to detect the active connection.")
	f.click(t, "Inspect local Wi-Fi")
	f.see(t, "Hidden by the system (pick it below)", "one probe failed", "Saved networks (1)", "Home")

	if n := asked.Load(); n != 0 {
		t.Fatalf("inspecting asked for %d passphrases", n)
	}

	f.click(t, "Show saved password of Home")
	f.see(t, "s3cret-pass")

	f.click(t, "Reveal / Hide")

	if f.tt.HasText("s3cret-pass") {
		t.Fatal("the passphrase stayed on the screen after hiding it")
	}

	f.app.dev.wifi.network.Set("Cafe")
	f.click(t, "Show saved password")
	f.see(t, "No password for this network")

	if f.app.dev.wifi.secret.Peek() != (wifiSecret{}) {
		t.Fatal("the passphrase of another network was kept")
	}

	checkHygiene(t, f.tt)
}
