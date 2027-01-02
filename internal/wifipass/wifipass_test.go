package wifipass

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
)

func TestWindowsParsersENAndPTBR(t *testing.T) {
	t.Parallel()

	sampleIf := `
    Name                   : Wi-Fi
    SSID                   : Studio-5G
    Radio type             : 802.11ax
    Authentication         : WPA3-Personal
    Signal                 : 92%
`
	net := parseWindowsInterfaces(sampleIf)
	if net == nil || net.SSID != "Studio-5G" || net.SignalPct != 92 || net.Security != "WPA3-Personal" {
		t.Fatalf("unexpected parsed interface: %+v", net)
	}

	samplePT := `
    Configurações de segurança
        Autenticação         : WPA2-Personal
        Conteúdo da Chave    : MinhaSenhaSegura!2026
`
	sec, pass := parseWindowsProfileDetail(samplePT)
	if sec != "WPA2-Personal" || pass != "MinhaSenhaSegura!2026" {
		t.Fatalf("unexpected PT-BR profile detail: sec=%q pass=%q", sec, pass)
	}

	profs := parseWindowsProfiles("    All User Profile     : Studio-5G\n    Todos os Perfis de Usuário : Casa-5G\n")
	if len(profs) != 2 || profs[0] != "Studio-5G" || profs[1] != "Casa-5G" {
		t.Fatalf("unexpected profiles: %v", profs)
	}
}

func TestLinuxAndDarwinParsersAndValidation(t *testing.T) {
	t.Parallel()

	net, profs := parseLinuxNMCLI("yes:OfficeNet:WPA2:84\nno:Guest:Open:50\n")
	if net == nil || net.SSID != "OfficeNet" || net.SignalPct != 84 || len(profs) != 2 {
		t.Fatalf("unexpected nmcli parse: %+v %+v", net, profs)
	}

	if got := parseDarwinAirport("Current Wi-Fi Network: Cafe-5G\n"); got != "Cafe-5G" {
		t.Fatalf("unexpected darwin airport parse: %q", got)
	}
	if got := parseDarwinAirport("You are not associated with an AirPort network.\n"); got != "" {
		t.Fatalf("expected empty SSID when unassociated, got %q", got)
	}
	if got := parseDarwinAirport("Current Wi-Fi Network: <redacted>\n"); got != "" {
		t.Fatalf("expected empty SSID when redacted, got %q", got)
	}

	hwPorts := `Hardware Port: Ethernet Adapter (en3)
Device: en3

Hardware Port: Wi-Fi
Device: en1
Ethernet Address: 60:3e:5f:1c:70:1e
`
	if dev := parseDarwinWiFiDevice(hwPorts); dev != "en1" {
		t.Fatalf("expected Wi-Fi device en1, got %q", dev)
	}

	prefs := parseDarwinPreferredNetworks("Preferred networks on en0:\n\tStudio-5G\n\tCafe\n\tStudio-5G\n")
	if len(prefs) != 2 || prefs[0] != "Studio-5G" || prefs[1] != "Cafe" {
		t.Fatalf("unexpected darwin preferred networks: %v", prefs)
	}

	if err := ValidateSSID("bad\x00ssid"); err == nil {
		t.Fatal("expected invalid SSID error")
	}
}

type exitError int

func (e exitError) Error() string { return "exit status" }
func (e exitError) ExitCode() int { return int(e) }

type reply struct {
	out, errOut string
	err         error
}

// fakeRun answers a command by its first argument and records what was asked.
func fakeRun(replies map[string]reply, asked *[]string) runFunc {
	return func(_ context.Context, tool engine.SysTool, args ...string) (string, string, error) {
		name := string(tool) + " " + args[0]
		*asked = append(*asked, name)
		r, ok := replies[name]
		if !ok {
			return "", "no such command", exitError(1)
		}
		return r.out, r.errOut, r.err
	}
}

const (
	redactedSummary = "<dictionary> {\n  BSSID : <redacted>\n  InterfaceType : WiFi\n" +
		"  LinkStatusActive : TRUE\n  SSID : <redacted>\n  Security : WPA2_PSK\n}\n"
	savedNetworks = "Preferred networks on en0:\n\tHome\n\tCafe\n"
)

func TestDarwinInspectOnAReleaseThatHidesTheNetworkName(t *testing.T) {
	t.Parallel()

	var asked []string
	res, err := inspect(t.Context(), "darwin", fakeRun(map[string]reply{
		"ipconfig getsummary":                         {out: redactedSummary},
		"networksetup -getairportnetwork":             {out: "You are not associated with an AirPort network.\n"},
		"networksetup -listpreferredwirelessnetworks": {out: savedNetworks},
	}, &asked))
	if err != nil {
		t.Fatal(err)
	}

	n := res.Connected
	if n == nil || !n.SSIDHidden || n.SSID != "" || n.Security != "WPA2" || n.Password != "" {
		t.Fatalf("connected = %+v", n)
	}
	if len(res.Profiles) != 2 || res.Profiles[0].Connected {
		t.Fatalf("profiles = %+v", res.Profiles)
	}
	if slices.ContainsFunc(asked, func(c string) bool { return strings.HasPrefix(c, "security") }) {
		t.Fatalf("inspecting read a passphrase, which prompts for an administrator: %v", asked)
	}
}

func TestDarwinInspectReportsTheLinkAndFailures(t *testing.T) {
	t.Parallel()

	var asked []string
	res, err := inspect(t.Context(), "darwin", fakeRun(map[string]reply{
		"ipconfig getsummary":                         {out: "  LinkStatusActive : FALSE\n"},
		"networksetup -listpreferredwirelessnetworks": {out: savedNetworks},
	}, &asked))
	if err != nil || res.Connected != nil || len(res.Warnings) != 0 {
		t.Fatalf("link down: %+v, %v", res, err)
	}

	res, err = inspect(t.Context(), "darwin", fakeRun(map[string]reply{
		"networksetup -listpreferredwirelessnetworks": {out: savedNetworks},
	}, &asked))
	if err != nil || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "no such command") {
		t.Fatalf("a failed probe must be said: %+v, %v", res, err)
	}

	if _, err = inspect(t.Context(), "darwin", fakeRun(nil, &asked)); err == nil {
		t.Fatal("expected an error when nothing could be read")
	}
}

func TestDarwinPasswordErrorsAreTold(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		reply reply
		want  error
	}{
		{reply{err: exitError(44)}, ErrPasswordNotFound},
		{reply{err: exitError(128)}, ErrAccessDenied},
		{reply{err: exitError(51)}, ErrAccessDenied},
	} {
		var asked []string
		_, _, err := profilePassword(t.Context(), "darwin",
			fakeRun(map[string]reply{"security find-generic-password": tc.reply}, &asked), "Home")
		if !errors.Is(err, tc.want) {
			t.Fatalf("err = %v, want %v", err, tc.want)
		}
	}

	var asked []string
	_, _, err := profilePassword(t.Context(), "darwin", fakeRun(map[string]reply{
		"security find-generic-password": {out: "must-not-leak", errOut: "security: broken", err: exitError(1)},
	}, &asked), "Home")
	if err == nil || strings.Contains(err.Error(), "must-not-leak") || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("err = %v", err)
	}

	_, pass, err := profilePassword(t.Context(), "darwin", fakeRun(map[string]reply{
		"security find-generic-password": {out: " spaced secret \n"},
	}, &asked), "Home")
	if err != nil || pass != " spaced secret " {
		t.Fatalf("pass = %q, %v", pass, err)
	}
}

func TestWindowsAndLinuxFailuresAreNotSwallowed(t *testing.T) {
	t.Parallel()

	for _, goos := range []string{"windows", "linux"} {
		var asked []string
		if _, err := inspect(t.Context(), goos, fakeRun(nil, &asked)); err == nil {
			t.Fatalf("%s: expected an error", goos)
		}
	}

	var asked []string
	res, err := inspect(t.Context(), "linux", fakeRun(map[string]reply{
		"nmcli -t": {out: "yes:OfficeNet:WPA2:84\n"},
	}, &asked))
	if err != nil || res.Connected == nil || len(res.Warnings) != 1 {
		t.Fatalf("a refused passphrase must be said: %+v, %v", res, err)
	}
}

func TestAProfileWithoutAReadablePassphraseIsSaid(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		goos    string
		replies map[string]reply
	}{
		"windows, no such profile": {"windows", map[string]reply{
			"netsh wlan": {out: "Profile \"Home\" is not found on the system.\n", err: exitError(1)},
		}},
		"windows, key withheld": {"windows", map[string]reply{
			"netsh wlan": {out: "    Authentication         : WPA2-Personal\n"},
		}},
		"linux, no such connection": {"linux", map[string]reply{
			"nmcli -s": {errOut: "Error: Home - no such connection profile.\n", err: exitError(10)},
		}},
		"linux, open network": {"linux", map[string]reply{"nmcli -s": {out: "\n"}}},
	} {
		var asked []string
		_, _, err := revealPassword(t.Context(), tc.goos, fakeRun(tc.replies, &asked), "Home")
		if !errors.Is(err, ErrPasswordNotFound) || strings.Contains(err.Error(), "Home") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
