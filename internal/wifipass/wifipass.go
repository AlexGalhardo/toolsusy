// Package wifipass reads the local machine's connected Wi-Fi network and saved
// Wi-Fi passphrases through allowlisted OS utilities in internal/engine.
//
// macOS hides the name of the connected network from apps without Location
// Services, and keeps passphrases in the System keychain, which asks for an
// administrator on every read. Inspect therefore never reads a passphrase
// there: ProfilePassword does, for a network the person picked.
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
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/qrcode"
)

// Network describes the currently connected Wi-Fi interface.
type Network struct {
	SSID string `json:"ssid"`
	// SSIDHidden is a connection whose name the system does not reveal.
	SSIDHidden bool   `json:"ssid_hidden,omitempty"`
	Interface  string `json:"interface"`
	Security   string `json:"security"`
	SignalPct  int    `json:"signal_pct"`
	Band       string `json:"band"`
	Password   string `json:"password"`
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
	// Warnings are the parts of the inspection that failed.
	Warnings []string `json:"warnings,omitempty"`
}

var (
	// ErrInvalidSSID is returned when an SSID contains disallowed control characters.
	ErrInvalidSSID = errors.New("wifipass: invalid SSID")
	// ErrPasswordNotFound is a network with no passphrase saved where this
	// computer lets it be read.
	ErrPasswordNotFound = errors.New("wifipass: no saved password for this network on this computer")
	// ErrAccessDenied is a system prompt canceled or refused.
	ErrAccessDenied = errors.New("wifipass: access to the saved password was canceled or denied")
)

// adminPromptTimeout leaves the person time to type an administrator password.
const adminPromptTimeout = 2 * time.Minute

// Exit statuses of security(1): the low byte of the Security framework's status.
const (
	securityItemNotFound          = 44
	securityInteractionNotAllowed = 36
	securityAuthFailed            = 51
	securityUserCanceled          = 128
)

// nmcliNotFound is nmcli's exit status for a connection that does not exist.
const nmcliNotFound = 10

type runFunc func(ctx context.Context, tool engine.SysTool, args ...string) (string, string, error)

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
	return inspect(ctx, runtime.GOOS, engine.RunSysCommand)
}

func inspect(ctx context.Context, goos string, run runFunc) (Result, error) {
	switch goos {
	case "windows":
		return inspectWindows(ctx, run)
	case "darwin":
		return inspectDarwin(ctx, run)
	case "linux":
		return inspectLinux(ctx, run)
	default:
		return Result{OS: goos}, fmt.Errorf("wifipass: unsupported OS %s", goos)
	}
}

// ProfilePassword reveals the saved passphrase for a specific local profile
// SSID. On macOS the system asks for an administrator, so call it only for an
// explicit request of the person, and never on a UI thread.
func ProfilePassword(ctx context.Context, ssid string) (string, string, error) {
	return revealPassword(ctx, runtime.GOOS, engine.RunSysCommand, ssid)
}

// revealPassword also says when the profile holds no readable passphrase (an
// open network, or a key Windows shows only to an administrator): an empty
// answer would look like a passphrase that is blank.
func revealPassword(ctx context.Context, goos string, run runFunc, ssid string) (string, string, error) {
	sec, pass, err := profilePassword(ctx, goos, run, ssid)
	if err == nil && pass == "" {
		return "", "", ErrPasswordNotFound
	}
	return sec, pass, err
}

func profilePassword(ctx context.Context, goos string, run runFunc, ssid string) (string, string, error) {
	if err := ValidateSSID(ssid); err != nil {
		return "", "", err
	}
	switch goos {
	case "windows":
		out, errOut, err := run(ctx, engine.SysNetsh, "wlan", "show", "profile", "name="+ssid, "key=clear")
		if err != nil && strings.TrimSpace(out) == "" {
			return "", "", commandError("netsh profile lookup", out, errOut, err)
		}
		sec, pass := parseWindowsProfileDetail(out)
		if err != nil && pass == "" {
			return "", "", ErrPasswordNotFound
		}
		return sec, pass, nil
	case "darwin":
		return darwinPassword(ctx, run, ssid)
	case "linux":
		out, errOut, err := run(
			ctx,
			engine.SysNMCLI,
			"-s",
			"-g",
			"802-11-wireless-security.psk",
			"connection",
			"show",
			ssid,
		)
		if code, ok := exitCode(err); ok && code == nmcliNotFound {
			// nmcli's own sentence names the network, and errors can be reported.
			return "", "", ErrPasswordNotFound
		}
		if err != nil {
			return "", "", commandError("nmcli lookup", "", errOut, err)
		}
		return "WPA", strings.TrimSpace(out), nil
	default:
		return "", "", fmt.Errorf("wifipass: unsupported OS %s", goos)
	}
}

func darwinPassword(ctx context.Context, run runFunc, ssid string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, adminPromptTimeout)
	defer cancel()

	out, errOut, err := run(
		ctx,
		engine.SysSecurity,
		"find-generic-password",
		"-D", "AirPort network password",
		"-a", ssid,
		"-w",
	)
	if err == nil {
		return "WPA", strings.TrimRight(out, "\r\n"), nil
	}

	if ctx.Err() != nil {
		return "", "", fmt.Errorf("wifipass: keychain lookup: %w", ctx.Err())
	}

	if code, ok := exitCode(err); ok {
		switch code {
		case securityItemNotFound:
			return "", "", ErrPasswordNotFound
		case securityUserCanceled, securityAuthFailed, securityInteractionNotAllowed:
			return "", "", ErrAccessDenied
		}
	}

	// Never the standard output, which is where the passphrase goes.
	return "", "", commandError("keychain lookup", "", errOut, err)
}

func exitCode(err error) (int, bool) {
	var exit interface{ ExitCode() int }
	if !errors.As(err, &exit) {
		return 0, false
	}
	return exit.ExitCode(), true
}

// commandError says why a system utility failed, with the first line it printed.
func commandError(what, stdout, stderr string, err error) error {
	detail, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	if detail == "" {
		detail, _, _ = strings.Cut(strings.TrimSpace(stdout), "\n")
	}
	if detail = strings.TrimSpace(detail); detail == "" {
		return fmt.Errorf("wifipass: %s: %w", what, err)
	}
	return fmt.Errorf("wifipass: %s: %w: %s", what, err, detail)
}

func inspectWindows(ctx context.Context, run runFunc) (Result, error) {
	res := Result{OS: "windows", Profiles: []Profile{}}

	ifOut, ifErrOut, ifErr := run(ctx, engine.SysNetsh, "wlan", "show", "interfaces")
	if ifErr != nil {
		ifErr = commandError("netsh interfaces", ifOut, ifErrOut, ifErr)
		res.Warnings = append(res.Warnings, ifErr.Error())
	} else if netInfo := parseWindowsInterfaces(ifOut); netInfo != nil && netInfo.SSID != "" {
		sec, pass, err := profilePassword(ctx, "windows", run, netInfo.SSID)
		if err != nil {
			res.Warnings = append(res.Warnings, err.Error())
		} else {
			if sec != "" && netInfo.Security == "" {
				netInfo.Security = sec
			}
			netInfo.Password = pass
		}
		res.Connected = netInfo
	}

	profOut, profErrOut, profErr := run(ctx, engine.SysNetsh, "wlan", "show", "profiles")
	if profErr != nil {
		profErr = commandError("netsh profiles", profOut, profErrOut, profErr)
		res.Warnings = append(res.Warnings, profErr.Error())
	} else {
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

	if ifErr != nil && profErr != nil {
		return res, errors.Join(ifErr, profErr)
	}

	return res, nil
}

func inspectDarwin(ctx context.Context, run runFunc) (Result, error) {
	res := Result{OS: "darwin", Profiles: []Profile{}}
	iface := "en0"
	if hwOut, _, err := run(ctx, engine.SysNetworkSetup, "-listallhardwareports"); err == nil {
		if detected := parseDarwinWiFiDevice(hwOut); detected != "" {
			iface = detected
		}
	}

	connected, connErr := darwinConnection(ctx, run, iface)
	if connErr != nil {
		res.Warnings = append(res.Warnings, connErr.Error())
	}
	res.Connected = connected

	activeSSID := ""
	seen := make(map[string]struct{})
	if connected != nil && connected.SSID != "" {
		activeSSID = connected.SSID
		seen[activeSSID] = struct{}{}
		res.Profiles = append(res.Profiles, Profile{SSID: activeSSID, Security: connected.Security, Connected: true})
	}

	prefOut, prefErrOut, prefErr := run(ctx, engine.SysNetworkSetup, "-listpreferredwirelessnetworks", iface)
	if prefErr != nil {
		prefErr = commandError("networksetup saved networks", prefOut, prefErrOut, prefErr)
		res.Warnings = append(res.Warnings, prefErr.Error())
	} else {
		for _, name := range parseDarwinPreferredNetworks(prefOut) {
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			res.Profiles = append(res.Profiles, Profile{SSID: name, Security: "Saved"})
		}
	}

	if connErr != nil && prefErr != nil {
		return res, errors.Join(connErr, prefErr)
	}

	return res, nil
}

// darwinConnection reads the current network of iface, or nil when there is
// none. ipconfig says whether the link is up on every release;
// "networksetup -getairportnetwork" answers "not associated" while connected on
// recent ones, so it is only asked for a name ipconfig redacted.
func darwinConnection(ctx context.Context, run runFunc, iface string) (*Network, error) {
	out, errOut, err := run(ctx, engine.SysIPConfig, "getsummary", iface)
	if err != nil {
		err = commandError("ipconfig summary", out, errOut, err)
	}

	sum := parseDarwinSummary(out)
	if err == nil && sum.linkKnown && !sum.linkUp {
		return nil, nil
	}

	ssid := sum.ssid
	if ssid == "" {
		if air, _, airErr := run(ctx, engine.SysNetworkSetup, "-getairportnetwork", iface); airErr == nil {
			ssid = parseDarwinAirport(air)
		}
	}

	if ssid == "" && !sum.linkUp {
		return nil, err
	}

	return &Network{SSID: ssid, SSIDHidden: ssid == "", Interface: iface, Security: sum.security}, nil
}

type darwinSummary struct {
	linkKnown, linkUp bool
	ssid, security    string
}

func parseDarwinSummary(raw string) darwinSummary {
	var sum darwinSummary
	for line := range strings.SplitSeq(raw, "\n") {
		key, val, ok := strings.Cut(line, " : ")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "LinkStatusActive":
			sum.linkKnown, sum.linkUp = true, strings.EqualFold(val, "TRUE")
		case "SSID":
			if !strings.EqualFold(val, "<redacted>") {
				sum.ssid = val
			}
		case "Security":
			sum.security = darwinSecurity(val)
		}
	}
	return sum
}

// darwinSecurity turns ipconfig's WPA2_PSK and the like into the names the
// Wi-Fi QR payload understands.
func darwinSecurity(raw string) string {
	up := strings.ToUpper(raw)
	for _, known := range []string{"WPA3", "WPA2", "WPA", "WEP"} {
		if strings.Contains(up, known) {
			return known
		}
	}
	if up == "NONE" || up == "OPEN" {
		return "Open"
	}
	return raw
}

func inspectLinux(ctx context.Context, run runFunc) (Result, error) {
	res := Result{OS: "linux", Profiles: []Profile{}}
	out, errOut, err := run(ctx, engine.SysNMCLI, "-t", "-f", "ACTIVE,SSID,SECURITY,SIGNAL", "dev", "wifi")
	if err != nil {
		return res, commandError("nmcli networks", "", errOut, err)
	}

	netInfo, profiles := parseLinuxNMCLI(out)
	if netInfo != nil && netInfo.SSID != "" {
		_, pass, perr := profilePassword(ctx, "linux", run, netInfo.SSID)
		if perr != nil {
			res.Warnings = append(res.Warnings, perr.Error())
		}
		netInfo.Password = pass
		res.Connected = netInfo
	}
	res.Profiles = profiles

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
