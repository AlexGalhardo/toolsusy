// Package wifipass reads the local machine's connected Wi-Fi network and saved
// Wi-Fi passphrases through allowlisted OS utilities in internal/engine.
//
// SECURITY: Callers MUST enforce local-only execution (Desktop, CLI, or
// APP_MODE=local loopback) and NEVER log passphrases.
package wifipass

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/qrcode"
)

// Network describes the currently connected Wi-Fi interface.
type Network struct {
	SSID      string `json:"ssid"`
	Interface string `json:"interface"`
	Security  string `json:"security"`
	SignalPct int    `json:"signal_pct"`
	Band      string `json:"band"`
	Password  string `json:"password"`
}

// Profile is one saved Wi-Fi profile on the local machine.
type Profile struct {
	SSID      string `json:"ssid"`
	Security  string `json:"security"`
	Connected bool   `json:"connected"`
}

// Result is the full response returned to the local Wi-Fi Password Viewer.
type Result struct {
	OS        string    `json:"os"`
	Connected *Network  `json:"connected"`
	Profiles  []Profile `json:"profiles"`
}

// ErrInvalidSSID is returned when an SSID contains disallowed control characters.
var ErrInvalidSSID = errors.New("wifipass: invalid SSID")

// ValidateSSID rejects empty, overly long, or control-character SSIDs.
func ValidateSSID(ssid string) error {
	if ssid == "" || len(ssid) > 128 {
		return ErrInvalidSSID
	}
	for _, r := range ssid {
		if r < 0x20 || r == 0x7f {
			return ErrInvalidSSID
		}
	}
	return nil
}

// QRPayload returns a standard WIFI: QR payload for a network.
func QRPayload(ssid, password, security string) string {
	return qrcode.WiFiPayload(ssid, password, security, false)
}

// Inspect detects the active Wi-Fi connection, its passphrase, and saved profiles.
func Inspect(ctx context.Context) (Result, error) {
	switch runtime.GOOS {
	case "windows":
		return inspectWindows(ctx)
	case "darwin":
		return inspectDarwin(ctx)
	case "linux":
		return inspectLinux(ctx)
	default:
		return Result{OS: runtime.GOOS}, fmt.Errorf("wifipass: unsupported OS %s", runtime.GOOS)
	}
}

// ProfilePassword reveals the saved passphrase for a specific local profile SSID.
func ProfilePassword(ctx context.Context, ssid string) (string, string, error) {
	if err := ValidateSSID(ssid); err != nil {
		return "", "", err
	}
	switch runtime.GOOS {
	case "windows":
		out, _, err := engine.RunSysCommand(ctx, engine.SysNetsh, "wlan", "show", "profile", "name="+ssid, "key=clear")
		if err != nil && strings.TrimSpace(out) == "" {
			return "", "", fmt.Errorf("wifipass: netsh profile lookup failed: %w", err)
		}
		sec, pass := parseWindowsProfileDetail(out)
		return sec, pass, nil
	case "darwin":
		out, _, err := engine.RunSysCommand(ctx, engine.SysSecurity, "find-generic-password", "-ga", ssid, "-w")
		if err != nil {
			return "", "", fmt.Errorf("wifipass: keychain lookup failed: %w", err)
		}
		return "WPA", strings.TrimSpace(out), nil
	case "linux":
		out, _, err := engine.RunSysCommand(
			ctx,
			engine.SysNMCLI,
			"-s",
			"-g",
			"802-11-wireless-security.psk",
			"connection",
			"show",
			ssid,
		)
		if err != nil {
			return "", "", fmt.Errorf("wifipass: nmcli lookup failed: %w", err)
		}
		return "WPA", strings.TrimSpace(out), nil
	default:
		return "", "", fmt.Errorf("wifipass: unsupported OS %s", runtime.GOOS)
	}
}

func inspectWindows(ctx context.Context) (Result, error) {
	res := Result{OS: "windows", Profiles: []Profile{}}

	ifOut, _, err := engine.RunSysCommand(ctx, engine.SysNetsh, "wlan", "show", "interfaces")
	if err == nil {
		if netInfo := parseWindowsInterfaces(ifOut); netInfo != nil && netInfo.SSID != "" {
			if sec, pass, perr := ProfilePassword(ctx, netInfo.SSID); perr == nil {
				if sec != "" && netInfo.Security == "" {
					netInfo.Security = sec
				}
				netInfo.Password = pass
			}
			res.Connected = netInfo
		}
	}

	profOut, _, perr := engine.RunSysCommand(ctx, engine.SysNetsh, "wlan", "show", "profiles")
	if perr == nil {
		activeSSID := ""
		if res.Connected != nil {
			activeSSID = res.Connected.SSID
		}
		for _, name := range parseWindowsProfiles(profOut) {
			res.Profiles = append(res.Profiles, Profile{
				SSID:      name,
				Security:  "Saved",
				Connected: activeSSID != "" && name == activeSSID,
			})
		}
	}

	return res, nil
}

func inspectDarwin(ctx context.Context) (Result, error) {
	res := Result{OS: "darwin", Profiles: []Profile{}}
	iface := "en0"
	if hwOut, _, err := engine.RunSysCommand(ctx, engine.SysNetworkSetup, "-listallhardwareports"); err == nil {
		if detected := parseDarwinWiFiDevice(hwOut); detected != "" {
			iface = detected
		}
	}

	activeSSID := ""
	if out, _, err := engine.RunSysCommand(ctx, engine.SysNetworkSetup, "-getairportnetwork", iface); err == nil {
		if ssid := parseDarwinAirport(out); ssid != "" {
			activeSSID = ssid
			_, pass, _ := ProfilePassword(ctx, ssid)
			res.Connected = &Network{
				SSID:      ssid,
				Interface: iface,
				Security:  "WPA",
				Password:  pass,
			}
		}
	}

	seen := make(map[string]struct{})
	if activeSSID != "" {
		seen[activeSSID] = struct{}{}
		res.Profiles = append(res.Profiles, Profile{SSID: activeSSID, Security: "WPA", Connected: true})
	}
	if prefOut, _, err := engine.RunSysCommand(
		ctx,
		engine.SysNetworkSetup,
		"-listpreferredwirelessnetworks",
		iface,
	); err == nil {
		for _, name := range parseDarwinPreferredNetworks(prefOut) {
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			res.Profiles = append(res.Profiles, Profile{
				SSID:      name,
				Security:  "Saved",
				Connected: activeSSID != "" && name == activeSSID,
			})
		}
	}

	return res, nil
}

func inspectLinux(ctx context.Context) (Result, error) {
	res := Result{OS: "linux", Profiles: []Profile{}}
	out, _, err := engine.RunSysCommand(ctx, engine.SysNMCLI, "-t", "-f", "ACTIVE,SSID,SECURITY,SIGNAL", "dev", "wifi")
	if err == nil {
		netInfo, profiles := parseLinuxNMCLI(out)
		if netInfo != nil && netInfo.SSID != "" {
			_, pass, _ := ProfilePassword(ctx, netInfo.SSID)
			netInfo.Password = pass
			res.Connected = netInfo
		}
		res.Profiles = profiles
	}
	return res, nil
}

var (
	reWinSignal = regexp.MustCompile(`(\d+)\s*%`)
	reWinProf   = regexp.MustCompile(
		`(?i)(?:All User Profile|Todos os Perfis de Usu[aá]rio|Perfil de todos los usuarios)\s*:\s*(.+)`,
	)
	reWinKey  = regexp.MustCompile(`(?i)(?:Key Content|Conte[uú]do da Chave|Contenido de la clave)\s*:\s*(.+)`)
	reWinAuth = regexp.MustCompile(`(?i)(?:Authentication|Autentica[cç][aã]o|Autenticaci[oó]n)\s*:\s*(.+)`)
)

func parseWindowsInterfaces(raw string) *Network {
	var n Network
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch {
		case key == "name" || key == "nome" || key == "nombre":
			if n.Interface == "" {
				n.Interface = val
			}
		case key == "ssid":
			if n.SSID == "" && val != "" {
				n.SSID = val
			}
		case strings.Contains(key, "authentication") || strings.Contains(key, "autentica"):
			if n.Security == "" {
				n.Security = val
			}
		case strings.Contains(key, "signal") || strings.Contains(key, "sinal") || strings.Contains(key, "se"):
			if m := reWinSignal.FindStringSubmatch(val); len(m) == 2 && n.SignalPct == 0 {
				n.SignalPct, _ = strconv.Atoi(m[1])
			}
		case strings.Contains(key, "radio") || strings.Contains(key, "band") || strings.Contains(key, "banda"):
			if n.Band == "" {
				n.Band = val
			}
		}
	}
	if n.SSID == "" {
		return nil
	}
	return &n
}

func parseWindowsProfiles(raw string) []string {
	var out []string
	seen := make(map[string]struct{})
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if m := reWinProf.FindStringSubmatch(line); len(m) == 2 {
			name := strings.TrimSpace(m[1])
			if name != "" {
				if _, ok := seen[name]; !ok {
					seen[name] = struct{}{}
					out = append(out, name)
				}
			}
		}
	}
	return out
}

func parseWindowsProfileDetail(raw string) (security, password string) {
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if security == "" {
			if m := reWinAuth.FindStringSubmatch(line); len(m) == 2 {
				security = strings.TrimSpace(m[1])
			}
		}
		if password == "" {
			if m := reWinKey.FindStringSubmatch(line); len(m) == 2 {
				password = strings.TrimSpace(m[1])
			}
		}
	}
	return security, password
}

func parseDarwinAirport(raw string) string {
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if !strings.Contains(strings.ToLower(key), "network") {
			continue
		}
		ssid := strings.TrimSpace(val)
		if ssid == "" || strings.EqualFold(ssid, "<redacted>") {
			return ""
		}
		return ssid
	}
	return ""
}

func parseDarwinWiFiDevice(raw string) string {
	inWiFi := false
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			inWiFi = false
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(v)
		switch key {
		case "hardware port":
			low := strings.ToLower(val)
			inWiFi = low == "wi-fi" || low == "airport"
		case "device":
			if inWiFi && val != "" {
				return val
			}
		}
	}
	return ""
}

func parseDarwinPreferredNetworks(raw string) []string {
	var out []string
	seen := make(map[string]struct{})
	for i, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if i == 0 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "preferred networks") {
			continue
		}
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func parseLinuxNMCLI(raw string) (*Network, []Profile) {
	var active *Network
	var profiles []Profile
	seen := make(map[string]struct{})
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		parts := strings.Split(strings.TrimSpace(line), ":")
		if len(parts) < 4 {
			continue
		}
		isYes := strings.EqualFold(parts[0], "yes") || strings.EqualFold(parts[0], "sim")
		ssid := strings.TrimSpace(parts[1])
		sec := strings.TrimSpace(parts[2])
		sig, _ := strconv.Atoi(strings.TrimSpace(parts[3]))
		if ssid == "" {
			continue
		}
		if _, ok := seen[ssid]; !ok {
			seen[ssid] = struct{}{}
			profiles = append(profiles, Profile{SSID: ssid, Security: sec, Connected: isYes})
		}
		if isYes && active == nil {
			active = &Network{
				SSID:      ssid,
				Interface: "wlan0",
				Security:  sec,
				SignalPct: sig,
			}
		}
	}
	return active, profiles
}
