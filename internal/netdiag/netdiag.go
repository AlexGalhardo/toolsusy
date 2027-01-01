// Package netdiag provides Network & Diagnostics tools: DNS lookup, Ping with
// latency/jitter/packet-loss, Traceroute, TCP/UDP port checking, and local
// listening ports with associated processes.
package netdiag

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
)

var (
	// ErrInvalidHost is returned when a host is malformed or starts with '-'.
	ErrInvalidHost = errors.New("netdiag: invalid hostname or IP address")
	// ErrPrivateAddressBlocked is returned when SSRF guard blocks a private/loopback IP.
	ErrPrivateAddressBlocked = errors.New("netdiag: private or loopback address blocked in server mode")
)

var reHostname = regexp.MustCompile(
	`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*\.?$`,
)

// ValidateHost ensures host is a valid IP address or RFC 1123 hostname and never starts with '-'.
func ValidateHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == "" || len(host) > 253 || strings.HasPrefix(host, "-") {
		return "", ErrInvalidHost
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return host, nil
	}
	if !reHostname.MatchString(host) {
		return "", ErrInvalidHost
	}
	return strings.TrimSuffix(host, "."), nil
}

// IsPrivateAddr reports whether addr is loopback, link-local, RFC1918/ULA, multicast, or unspecified.
func IsPrivateAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		addr.IsInterfaceLocalMulticast()
}

// ResolveAndGuard resolves host and blocks private/loopback IPs when allowPrivate is false.
func ResolveAndGuard(ctx context.Context, rawHost string, allowPrivate bool) (string, []netip.Addr, error) {
	host, err := ValidateHost(rawHost)
	if err != nil {
		return "", nil, err
	}
	if addr, perr := netip.ParseAddr(host); perr == nil {
		if !allowPrivate && IsPrivateAddr(addr) {
			return "", nil, ErrPrivateAddressBlocked
		}
		return host, []netip.Addr{addr}, nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return host, nil, fmt.Errorf("netdiag: DNS resolution failed for %s: %w", host, err)
	}
	if !allowPrivate && slices.ContainsFunc(ips, IsPrivateAddr) {
		return host, nil, ErrPrivateAddressBlocked
	}
	return host, ips, nil
}

// DNSRecord is one resolved DNS record.
type DNSRecord struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// DNSResult is the output of LookupDNS.
type DNSResult struct {
	Host      string      `json:"host"`
	LatencyMs float64     `json:"latency_ms"`
	Records   []DNSRecord `json:"records"`
}

// LookupDNS resolves A, AAAA, CNAME, MX, NS, TXT, and PTR records for host.
func LookupDNS(ctx context.Context, rawHost string, types []string, allowPrivate bool) (DNSResult, error) {
	host, err := ValidateHost(rawHost)
	if err != nil {
		return DNSResult{}, err
	}
	if !allowPrivate {
		if addr, perr := netip.ParseAddr(host); perr == nil && IsPrivateAddr(addr) {
			return DNSResult{}, ErrPrivateAddressBlocked
		}
	}
	if len(types) == 0 {
		types = []string{"A", "AAAA", "MX", "NS", "TXT", "CNAME"}
	}
	start := time.Now()
	r := net.DefaultResolver
	out := DNSResult{Host: host, Records: []DNSRecord{}}

	for _, t := range types {
		rt := strings.ToUpper(strings.TrimSpace(t))
		switch rt {
		case "A":
			if ips, err := r.LookupNetIP(ctx, "ip4", host); err == nil {
				for _, ip := range ips {
					if !allowPrivate && IsPrivateAddr(ip) {
						continue
					}
					out.Records = append(out.Records, DNSRecord{Type: "A", Value: ip.String()})
				}
			}
		case "AAAA":
			if ips, err := r.LookupNetIP(ctx, "ip6", host); err == nil {
				for _, ip := range ips {
					if !allowPrivate && IsPrivateAddr(ip) {
						continue
					}
					out.Records = append(out.Records, DNSRecord{Type: "AAAA", Value: ip.String()})
				}
			}
		case "CNAME":
			if cname, err := r.LookupCNAME(
				ctx,
				host,
			); err == nil && cname != "" &&
				strings.TrimSuffix(cname, ".") != host {
				out.Records = append(out.Records, DNSRecord{Type: "CNAME", Value: cname})
			}
		case "MX":
			if mxs, err := r.LookupMX(ctx, host); err == nil {
				for _, mx := range mxs {
					out.Records = append(
						out.Records,
						DNSRecord{Type: "MX", Value: fmt.Sprintf("%d %s", mx.Pref, mx.Host)},
					)
				}
			}
		case "NS":
			if nss, err := r.LookupNS(ctx, host); err == nil {
				for _, ns := range nss {
					out.Records = append(out.Records, DNSRecord{Type: "NS", Value: ns.Host})
				}
			}
		case "TXT":
			if txts, err := r.LookupTXT(ctx, host); err == nil {
				for _, txt := range txts {
					out.Records = append(out.Records, DNSRecord{Type: "TXT", Value: txt})
				}
			}
		case "PTR":
			if ptrs, err := r.LookupAddr(ctx, host); err == nil {
				for _, ptr := range ptrs {
					out.Records = append(out.Records, DNSRecord{Type: "PTR", Value: ptr})
				}
			}
		}
	}

	out.LatencyMs = math.Round(float64(time.Since(start).Microseconds())/10.0) / 100.0
	return out, nil
}

// PingResult summarizes latency, jitter, and packet loss.
type PingResult struct {
	Host        string    `json:"host"`
	ResolvedIP  string    `json:"resolved_ip"`
	DNSLookupMs float64   `json:"dns_lookup_ms"`
	Sent        int       `json:"sent"`
	Received    int       `json:"received"`
	LossPct     float64   `json:"loss_pct"`
	MinMs       float64   `json:"min_ms"`
	AvgMs       float64   `json:"avg_ms"`
	MaxMs       float64   `json:"max_ms"`
	JitterMs    float64   `json:"jitter_ms"`
	SamplesMs   []float64 `json:"samples_ms"`
	Raw         string    `json:"raw"`
}

// RunPing runs 1..20 ICMP ping probes through engine.RunSysCommand.
func RunPing(ctx context.Context, rawHost string, count int, allowPrivate bool) (PingResult, error) {
	dnsStart := time.Now()
	host, ips, err := ResolveAndGuard(ctx, rawHost, allowPrivate)
	if err != nil {
		return PingResult{}, err
	}
	dnsMs := math.Round(float64(time.Since(dnsStart).Microseconds())/10.0) / 100.0
	if count <= 0 {
		count = 4
	}
	if count > 20 {
		count = 20
	}
	target := host
	resolvedIP := ""
	if len(ips) > 0 {
		resolvedIP = ips[0].String()
		target = resolvedIP
	}

	args := pingArgsForOS(runtime.GOOS, count, target)

	stdout, stderr, runErr := engine.RunSysCommand(ctx, engine.SysPing, args...)
	raw := strings.TrimSpace(stdout)
	if raw == "" && strings.TrimSpace(stderr) != "" {
		raw = strings.TrimSpace(stderr)
	}
	if raw == "" && runErr != nil {
		return PingResult{}, fmt.Errorf("netdiag: ping failed: %w", runErr)
	}

	res := parsePingOutput(host, resolvedIP, dnsMs, count, raw)
	return res, nil
}

func pingArgsForOS(goos string, count int, target string) []string {
	c := strconv.Itoa(count)
	switch goos {
	case "windows":
		return []string{"-n", c, "-w", "2000", target}
	case "darwin":
		// macOS ping -W expects milliseconds, unlike Linux iputils ping (seconds).
		return []string{"-c", c, "-W", "2000", target}
	default:
		return []string{"-c", c, "-W", "2", target}
	}
}

var rePingRTT = regexp.MustCompile(`(?i)(?:time|tempo)\s*[=<]\s*(\d+(?:[.,]\d+)?)\s*ms`)

func parsePingOutput(host, resolvedIP string, dnsMs float64, sent int, raw string) PingResult {
	var samples []float64
	for _, m := range rePingRTT.FindAllStringSubmatch(raw, -1) {
		valStr := strings.ReplaceAll(m[1], ",", ".")
		if v, err := strconv.ParseFloat(valStr, 64); err == nil {
			samples = append(samples, v)
		}
	}
	received := len(samples)
	if received > sent {
		sent = received
	}
	loss := 100.0
	if sent > 0 {
		loss = math.Round(float64(sent-received)/float64(sent)*10000.0) / 100.0
	}
	var minV, maxV, sum, jitter float64
	if received > 0 {
		minV, maxV = samples[0], samples[0]
		for i, v := range samples {
			sum += v
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
			if i > 0 {
				jitter += math.Abs(v - samples[i-1])
			}
		}
		if received > 1 {
			jitter /= float64(received - 1)
		}
	}
	avgV := 0.0
	if received > 0 {
		avgV = sum / float64(received)
	}
	if samples == nil {
		samples = []float64{}
	}
	return PingResult{
		Host:        host,
		ResolvedIP:  resolvedIP,
		DNSLookupMs: dnsMs,
		Sent:        sent,
		Received:    received,
		LossPct:     loss,
		MinMs:       round2(minV),
		AvgMs:       round2(avgV),
		MaxMs:       round2(maxV),
		JitterMs:    round2(jitter),
		SamplesMs:   samples,
		Raw:         raw,
	}
}

// TraceHop is one hop along a traceroute path.
type TraceHop struct {
	Hop  int      `json:"hop"`
	IP   string   `json:"ip"`
	RTTs []string `json:"rtts"`
}

// TracerouteResult holds the structured hops and raw output.
type TracerouteResult struct {
	Host string     `json:"host"`
	Hops []TraceHop `json:"hops"`
	Raw  string     `json:"raw"`
}

// RunTraceroute traces the network path (up to 30 hops) via engine.RunSysCommand.
func RunTraceroute(ctx context.Context, rawHost string, maxHops int, allowPrivate bool) (TracerouteResult, error) {
	host, ips, err := ResolveAndGuard(ctx, rawHost, allowPrivate)
	if err != nil {
		return TracerouteResult{}, err
	}
	if maxHops <= 0 {
		maxHops = 15
	}
	if maxHops > 30 {
		maxHops = 30
	}
	target := host
	if len(ips) > 0 {
		target = ips[0].String()
	}

	var tool engine.SysTool
	var args []string
	if runtime.GOOS == "windows" {
		tool = engine.SysTracert
		args = []string{"-d", "-h", strconv.Itoa(maxHops), "-w", "1000", target}
	} else {
		tool = engine.SysTraceroute
		args = []string{"-n", "-m", strconv.Itoa(maxHops), "-w", "1", target}
	}

	stdout, stderr, runErr := engine.RunSysCommand(ctx, tool, args...)
	raw := strings.TrimSpace(stdout)
	if raw == "" && strings.TrimSpace(stderr) != "" {
		raw = strings.TrimSpace(stderr)
	}
	if raw == "" && runErr != nil {
		return TracerouteResult{}, fmt.Errorf("netdiag: traceroute failed: %w", runErr)
	}
	return TracerouteResult{
		Host: host,
		Hops: parseTracerouteOutput(raw),
		Raw:  raw,
	}, nil
}

var (
	reHopLine = regexp.MustCompile(`^\s*(\d+)\s+(.+)$`)
	reIPToken = regexp.MustCompile(`(?:\d{1,3}\.){3}\d{1,3}|(?:[0-9a-fA-F]{0,4}:){2,7}[0-9a-fA-F]{0,4}`)
	reRTTTok  = regexp.MustCompile(`(?:<\s*1|\d+(?:\.\d+)?)\s*ms|\*`)
)

func parseTracerouteOutput(raw string) []TraceHop {
	hops := []TraceHop{}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		m := reHopLine.FindStringSubmatch(line)
		if len(m) != 3 {
			continue
		}
		num, err := strconv.Atoi(m[1])
		if err != nil || num <= 0 || num > 64 {
			continue
		}
		body := m[2]
		ip := "*"
		if found := reIPToken.FindString(body); found != "" {
			ip = found
		}
		rtts := reRTTTok.FindAllString(body, 3)
		if rtts == nil {
			rtts = []string{}
		}
		hops = append(hops, TraceHop{Hop: num, IP: ip, RTTs: rtts})
	}
	return hops
}

// PortProbeResult describes one TCP or UDP port check.
type PortProbeResult struct {
	Port      int     `json:"port"`
	Protocol  string  `json:"protocol"`
	Status    string  `json:"status"` // "open", "closed", "filtered"
	LatencyMs float64 `json:"latency_ms"`
}

// CheckPorts probes up to 20 TCP or UDP ports on rawHost with a strict <= 2s timeout per port.
func CheckPorts(
	ctx context.Context,
	rawHost string,
	ports []int,
	protocol string,
	allowPrivate bool,
) ([]PortProbeResult, error) {
	_, ips, err := ResolveAndGuard(ctx, rawHost, allowPrivate)
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, errors.New("netdiag: at least one port is required")
	}
	if len(ports) > 20 {
		return nil, errors.New("netdiag: maximum 20 ports per check")
	}
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto != "udp" {
		proto = "tcp"
	}
	ipStr := ips[0].String()
	dialer := net.Dialer{Timeout: 2 * time.Second}
	results := make([]PortProbeResult, 0, len(ports))

	for _, p := range ports {
		if p < 1 || p > 65535 {
			results = append(results, PortProbeResult{Port: p, Protocol: proto, Status: "invalid"})
			continue
		}
		addr := net.JoinHostPort(ipStr, strconv.Itoa(p))
		start := time.Now()
		conn, derr := dialer.DialContext(ctx, proto, addr)
		ms := round2(float64(time.Since(start).Microseconds()) / 1000.0)
		if derr == nil {
			_ = conn.Close()
			status := "open"
			if proto == "udp" {
				status = "open|filtered"
			}
			results = append(results, PortProbeResult{Port: p, Protocol: proto, Status: status, LatencyMs: ms})
			continue
		}
		status := "closed"
		var ne net.Error
		if errors.As(derr, &ne) && ne.Timeout() {
			status = "filtered"
		}
		results = append(results, PortProbeResult{Port: p, Protocol: proto, Status: status, LatencyMs: ms})
	}
	return results, nil
}

// LocalPort is one locally bound TCP/UDP socket and its owning process.
type LocalPort struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	State    string `json:"state"`
	PID      int    `json:"pid"`
	Process  string `json:"process"`
}

// ListLocalPorts inspects local listening TCP and UDP ports with process names.
// SECURITY: Callers MUST enforce local-only execution.
func ListLocalPorts(ctx context.Context) ([]LocalPort, error) {
	switch runtime.GOOS {
	case "windows":
		return listLocalPortsWindows(ctx)
	case "darwin":
		return listLocalPortsDarwin(ctx)
	default:
		return listLocalPortsLinux(ctx)
	}
}

func listLocalPortsWindows(ctx context.Context) ([]LocalPort, error) {
	netOut, _, err := engine.RunSysCommand(ctx, engine.SysNetstat, "-ano")
	if err != nil && strings.TrimSpace(netOut) == "" {
		return nil, fmt.Errorf("netdiag: netstat failed: %w", err)
	}
	procMap := make(map[int]string)
	if taskOut, _, terr := engine.RunSysCommand(ctx, engine.SysTasklist, "/FO", "CSV", "/NH"); terr == nil {
		procMap = parseWindowsTasklistCSV(taskOut)
	}
	return parseWindowsNetstat(netOut, procMap), nil
}

func parseWindowsTasklistCSV(raw string) map[int]string {
	out := make(map[int]string)
	r := csv.NewReader(strings.NewReader(raw))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return out
	}
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		pid, perr := strconv.Atoi(strings.TrimSpace(row[1]))
		if perr == nil && pid > 0 {
			out[pid] = strings.TrimSpace(row[0])
		}
	}
	return out
}

func parseWindowsNetstat(raw string, procs map[int]string) []LocalPort {
	out := []LocalPort{}
	seen := make(map[string]struct{})
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		proto := strings.ToUpper(fields[0])
		if proto != "TCP" && proto != "UDP" {
			continue
		}
		localAddr, portStr, ok := splitHostPortLoose(fields[1])
		if !ok {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 {
			continue
		}
		state := "OPEN"
		pidField := fields[len(fields)-1]
		if proto == "TCP" {
			if len(fields) < 5 {
				continue
			}
			state = strings.ToUpper(fields[3])
			if state != "LISTENING" && state != "LISTEN" && state != "OUVINDO" {
				continue
			}
			state = "LISTEN"
			pidField = fields[4]
		}
		pid, _ := strconv.Atoi(pidField)
		key := fmt.Sprintf("%s|%s|%d|%d", proto, localAddr, port, pid)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		proc := procs[pid]
		if proc == "" {
			proc = "unknown"
		}
		out = append(out, LocalPort{
			Protocol: proto,
			Address:  localAddr,
			Port:     port,
			State:    state,
			PID:      pid,
			Process:  proc,
		})
	}
	slices.SortFunc(out, func(a, b LocalPort) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		return strings.Compare(a.Protocol, b.Protocol)
	})
	return out
}

func listLocalPortsLinux(ctx context.Context) ([]LocalPort, error) {
	out, _, err := engine.RunSysCommand(ctx, engine.SysSS, "-tulnp")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, fmt.Errorf("netdiag: ss failed: %w", err)
	}
	return parseLinuxSS(out), nil
}

var reSSProc = regexp.MustCompile(`"([^"]+)",pid=(\d+)`)

func parseLinuxSS(raw string) []LocalPort {
	res := []LocalPort{}
	for line := range strings.SplitSeq(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		proto := strings.ToUpper(fields[0])
		if !strings.HasPrefix(proto, "TCP") && !strings.HasPrefix(proto, "UDP") {
			continue
		}
		addr, portStr, ok := splitHostPortLoose(fields[4])
		if !ok {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 {
			continue
		}
		pid := 0
		proc := "unknown"
		if m := reSSProc.FindStringSubmatch(line); len(m) == 3 {
			proc = m[1]
			pid, _ = strconv.Atoi(m[2])
		}
		res = append(res, LocalPort{
			Protocol: proto[:3],
			Address:  addr,
			Port:     port,
			State:    fields[1],
			PID:      pid,
			Process:  proc,
		})
	}
	return res
}

func listLocalPortsDarwin(ctx context.Context) ([]LocalPort, error) {
	out, _, err := engine.RunSysCommand(ctx, engine.SysLsof, "-i", "-P", "-n")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, fmt.Errorf("netdiag: lsof failed: %w", err)
	}
	return parseDarwinLsof(out), nil
}

func parseDarwinLsof(raw string) []LocalPort {
	res := []LocalPort{}
	seen := make(map[string]struct{})
	for line := range strings.SplitSeq(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 9 || fields[0] == "COMMAND" {
			continue
		}
		proto := strings.ToUpper(fields[7])
		if proto != "TCP" && proto != "UDP" {
			continue
		}
		state := "OPEN"
		if proto == "TCP" {
			if !strings.Contains(line, "(LISTEN)") {
				continue
			}
			state = "LISTEN"
		}
		addr, portStr, ok := splitHostPortLoose(fields[8])
		if !ok {
			continue
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port <= 0 {
			continue
		}
		pid, _ := strconv.Atoi(fields[1])
		key := fmt.Sprintf("%s|%s|%d|%d", proto, addr, port, pid)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		res = append(res, LocalPort{
			Protocol: proto,
			Address:  addr,
			Port:     port,
			State:    state,
			PID:      pid,
			Process:  fields[0],
		})
	}
	slices.SortFunc(res, func(a, b LocalPort) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		return strings.Compare(a.Protocol, b.Protocol)
	})
	return res
}

func splitHostPortLoose(raw string) (host, port string, ok bool) {
	idx := strings.LastIndex(raw, ":")
	if idx <= 0 || idx == len(raw)-1 {
		return "", "", false
	}
	host = strings.Trim(raw[:idx], "[]")
	port = raw[idx+1:]
	return host, port, true
}

func round2(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}
