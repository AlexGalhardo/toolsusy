package wifipass

import "testing"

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
