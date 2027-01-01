// Package sysinfo collects local machine hardware, OS, storage, GPU, and
// network interface telemetry in pure Go + allowlisted internal/engine calls.
package sysinfo

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
)

// DiskInfo describes one mounted storage volume.
type DiskInfo struct {
	Mount      string  `json:"mount"`
	FileSystem string  `json:"filesystem"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	FreeBytes  uint64  `json:"free_bytes"`
	UsedPct    float64 `json:"used_pct"`
}

// GPUInfo describes one graphics adapter.
type GPUInfo struct {
	Name          string `json:"name"`
	VRAMBytes     uint64 `json:"vram_bytes"`
	DriverVersion string `json:"driver_version"`
}

// NetInterface describes one local network interface.
type NetInterface struct {
	Name      string   `json:"name"`
	Up        bool     `json:"up"`
	MAC       string   `json:"mac"`
	Addresses []string `json:"addresses"`
}

// Snapshot holds full local system telemetry.
type Snapshot struct {
	OS             string         `json:"os"`
	OSVersion      string         `json:"os_version"`
	Arch           string         `json:"arch"`
	GoVersion      string         `json:"go_version"`
	Hostname       string         `json:"hostname"`
	UptimeSeconds  uint64         `json:"uptime_seconds"`
	CPUModel       string         `json:"cpu_model"`
	CPUCores       int            `json:"cpu_cores"`
	CPULoadPct     float64        `json:"cpu_load_pct"`
	RAMTotalBytes  uint64         `json:"ram_total_bytes"`
	RAMUsedBytes   uint64         `json:"ram_used_bytes"`
	RAMFreeBytes   uint64         `json:"ram_free_bytes"`
	RAMUsedPct     float64        `json:"ram_used_pct"`
	Disks          []DiskInfo     `json:"disks"`
	GPUs           []GPUInfo      `json:"gpus"`
	NetworkIfaces  []NetInterface `json:"network_interfaces"`
	CollectedAtUTC string         `json:"collected_at_utc"`
}

// Collect gathers current host system telemetry.
func Collect(ctx context.Context) Snapshot {
	host, _ := os.Hostname()
	snap := Snapshot{
		OS:             runtime.GOOS,
		OSVersion:      runtime.GOOS,
		Arch:           runtime.GOARCH,
		GoVersion:      runtime.Version(),
		Hostname:       host,
		CPUCores:       runtime.NumCPU(),
		Disks:          []DiskInfo{},
		GPUs:           []GPUInfo{},
		NetworkIfaces:  collectNetworkInterfaces(),
		CollectedAtUTC: time.Now().UTC().Format(time.RFC3339),
	}

	switch runtime.GOOS {
	case "windows":
		collectWindows(ctx, &snap)
	case "linux":
		collectLinux(ctx, &snap)
	case "darwin":
		collectDarwin(ctx, &snap)
	}
	if snap.RAMTotalBytes > 0 {
		snap.RAMUsedPct = float64(snap.RAMUsedBytes) / float64(snap.RAMTotalBytes) * 100.0
	}
	return snap
}

func collectNetworkInterfaces() []NetInterface {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []NetInterface{}
	}
	out := make([]NetInterface, 0, len(ifaces))
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		ipStrings := make([]string, 0, len(addrs))
		for _, a := range addrs {
			ipStrings = append(ipStrings, a.String())
		}
		out = append(out, NetInterface{
			Name:      iface.Name,
			Up:        iface.Flags&net.FlagUp != 0,
			MAC:       iface.HardwareAddr.String(),
			Addresses: ipStrings,
		})
	}
	return out
}

func collectWindows(ctx context.Context, snap *Snapshot) {
	script := `$os = Get-CimInstance Win32_OperatingSystem
$cpu = Get-CimInstance Win32_Processor | Select-Object -First 1
$disks = @(Get-CimInstance Win32_LogicalDisk -Filter "DriveType=3" | ForEach-Object { @{ mount=$_.DeviceID; fs=$_.FileSystem; total=[uint64]$_.Size; free=[uint64]$_.FreeSpace } })
$gpus = @(Get-CimInstance Win32_VideoController | ForEach-Object { @{ name=$_.Name; vram=[uint64]$_.AdapterRAM; driver=$_.DriverVersion } })
$uptime = [uint64]((Get-Date) - $os.LastBootUpTime).TotalSeconds
@{
  os_version = "$($os.Caption) ($($os.BuildNumber))"
  uptime = $uptime
  cpu_model = "$($cpu.Name)".Trim()
  cpu_load = [double]$cpu.LoadPercentage
  ram_total = [uint64]$os.TotalVisibleMemorySize * 1024
  ram_free = [uint64]$os.FreePhysicalMemory * 1024
  disks = $disks
  gpus = $gpus
} | ConvertTo-Json -Depth 4 -Compress`

	out, _, err := engine.RunSysCommand(ctx, engine.SysPowerShell, "-NoProfile", "-NonInteractive", "-Command", script)
	if err != nil || strings.TrimSpace(out) == "" {
		return
	}
	var payload struct {
		OSVersion string  `json:"os_version"`
		Uptime    uint64  `json:"uptime"`
		CPUModel  string  `json:"cpu_model"`
		CPULoad   float64 `json:"cpu_load"`
		RAMTotal  uint64  `json:"ram_total"`
		RAMFree   uint64  `json:"ram_free"`
		Disks     []struct {
			Mount string `json:"mount"`
			FS    string `json:"fs"`
			Total uint64 `json:"total"`
			Free  uint64 `json:"free"`
		} `json:"disks"`
		GPUs []struct {
			Name   string `json:"name"`
			VRAM   uint64 `json:"vram"`
			Driver string `json:"driver"`
		} `json:"gpus"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &payload); err != nil {
		return
	}
	if payload.OSVersion != "" {
		snap.OSVersion = payload.OSVersion
	}
	snap.UptimeSeconds = payload.Uptime
	snap.CPUModel = payload.CPUModel
	snap.CPULoadPct = payload.CPULoad
	snap.RAMTotalBytes = payload.RAMTotal
	snap.RAMFreeBytes = payload.RAMFree
	if payload.RAMTotal >= payload.RAMFree {
		snap.RAMUsedBytes = payload.RAMTotal - payload.RAMFree
	}
	for _, d := range payload.Disks {
		used := uint64(0)
		pct := 0.0
		if d.Total >= d.Free {
			used = d.Total - d.Free
		}
		if d.Total > 0 {
			pct = float64(used) / float64(d.Total) * 100.0
		}
		snap.Disks = append(snap.Disks, DiskInfo{
			Mount:      d.Mount,
			FileSystem: d.FS,
			TotalBytes: d.Total,
			UsedBytes:  used,
			FreeBytes:  d.Free,
			UsedPct:    pct,
		})
	}
	for _, g := range payload.GPUs {
		if strings.TrimSpace(g.Name) != "" {
			snap.GPUs = append(snap.GPUs, GPUInfo{Name: g.Name, VRAMBytes: g.VRAM, DriverVersion: g.Driver})
		}
	}
}

func collectLinux(ctx context.Context, snap *Snapshot) {
	if out, _, err := engine.RunSysCommand(ctx, engine.SysUname, "-sr"); err == nil && strings.TrimSpace(out) != "" {
		snap.OSVersion = strings.TrimSpace(out)
	}
	if raw, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for line := range strings.SplitSeq(string(raw), "\n") {
			if strings.HasPrefix(line, "model name") {
				if _, val, ok := strings.Cut(line, ":"); ok {
					snap.CPUModel = strings.TrimSpace(val)
					break
				}
			}
		}
	}
	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) > 0 {
			if secs, err := strconv.ParseFloat(fields[0], 64); err == nil && secs > 0 {
				snap.UptimeSeconds = uint64(secs)
			}
		}
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		var totalKB, availKB uint64
		for line := range strings.SplitSeq(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			v, _ := strconv.ParseUint(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				totalKB = v
			case "MemAvailable:":
				availKB = v
			}
		}
		snap.RAMTotalBytes = totalKB * 1024
		snap.RAMFreeBytes = availKB * 1024
		if totalKB >= availKB {
			snap.RAMUsedBytes = (totalKB - availKB) * 1024
		}
	}
	if out, _, err := engine.RunSysCommand(ctx, engine.SysDF, "-B1", "-T"); err == nil {
		snap.Disks = parseDFOutput(out, false)
	}
}

func collectDarwin(ctx context.Context, snap *Snapshot) {
	if out, _, err := engine.RunSysCommand(ctx, engine.SysUname, "-sr"); err == nil && strings.TrimSpace(out) != "" {
		snap.OSVersion = strings.TrimSpace(out)
	}
	if out, _, err := engine.RunSysCommand(ctx, engine.SysSysctl, "-n", "machdep.cpu.brand_string"); err == nil {
		snap.CPUModel = strings.TrimSpace(out)
	}
	if out, _, err := engine.RunSysCommand(ctx, engine.SysSysctl, "-n", "hw.memsize"); err == nil {
		if total, err := strconv.ParseUint(strings.TrimSpace(out), 10, 64); err == nil {
			snap.RAMTotalBytes = total
		}
	}
	if out, _, err := engine.RunSysCommand(ctx, engine.SysVMStat); err == nil && snap.RAMTotalBytes > 0 {
		used, free := parseDarwinVMStat(out, snap.RAMTotalBytes)
		snap.RAMUsedBytes = used
		snap.RAMFreeBytes = free
	}
	if out, _, err := engine.RunSysCommand(ctx, engine.SysDF, "-k"); err == nil {
		snap.Disks = parseDFOutput(out, true)
	}
}

func parseDarwinVMStat(raw string, totalBytes uint64) (usedBytes, freeBytes uint64) {
	var pageSize uint64 = 4096
	var freePages, speculativePages, inactivePages, purgeablePages uint64
	for line := range strings.SplitSeq(raw, "\n") {
		if strings.Contains(line, "page size of ") {
			if _, after, ok := strings.Cut(line, "page size of "); ok {
				num := strings.Fields(after)
				if len(num) > 0 {
					if ps, err := strconv.ParseUint(num[0], 10, 64); err == nil && ps > 0 {
						pageSize = ps
					}
				}
			}
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(val), "."), 10, 64)
		if err != nil {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Pages free":
			freePages = n
		case "Pages speculative":
			speculativePages = n
		case "Pages inactive":
			inactivePages = n
		case "Pages purgeable":
			purgeablePages = n
		}
	}
	avail := min((freePages+speculativePages+inactivePages+purgeablePages)*pageSize, totalBytes)
	return totalBytes - avail, avail
}

func parseDFOutput(raw string, kiloBlocks bool) []DiskInfo {
	out := []DiskInfo{}
	for i, line := range strings.Split(raw, "\n") {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		if !strings.HasPrefix(fields[0], "/dev/") {
			continue
		}
		fs := "disk"
		totalIdx := 1
		// Linux `df -B1 -T` puts the filesystem type in column 1 (non-numeric);
		// macOS `df -k` puts numeric 1024-blocks directly in column 1.
		if _, err := strconv.ParseUint(fields[1], 10, 64); err != nil && len(fields) >= 7 {
			fs = fields[1]
			totalIdx = 2
		}
		if len(fields) <= totalIdx+3 {
			continue
		}
		total, errT := strconv.ParseUint(fields[totalIdx], 10, 64)
		used, errU := strconv.ParseUint(fields[totalIdx+1], 10, 64)
		free, errF := strconv.ParseUint(fields[totalIdx+2], 10, 64)
		if errT != nil || errU != nil || errF != nil {
			continue
		}
		if kiloBlocks {
			total *= 1024
			used *= 1024
			free *= 1024
		}
		mountStart := totalIdx + 4
		// macOS `df -k` adds iused, ifree, %iused before "Mounted on".
		if kiloBlocks && len(fields) >= totalIdx+8 && strings.HasSuffix(fields[totalIdx+6], "%") {
			mountStart = totalIdx + 7
		}
		mount := fields[len(fields)-1]
		if mountStart < len(fields) {
			mount = strings.Join(fields[mountStart:], " ")
		}
		pct := 0.0
		if total > 0 {
			pct = float64(used) / float64(total) * 100.0
		}
		out = append(out, DiskInfo{
			Mount:      mount,
			FileSystem: fs,
			TotalBytes: total,
			UsedBytes:  used,
			FreeBytes:  free,
			UsedPct:    pct,
		})
	}
	return out
}

// FormatMarkdown builds a copyable Markdown summary of snap.
func FormatMarkdown(s Snapshot) string {
	var b strings.Builder
	b.WriteString("# System Information\n\n")
	fmt.Fprintf(&b, "- **OS**: %s (%s)\n", s.OSVersion, s.Arch)
	fmt.Fprintf(&b, "- **Hostname**: %s\n", s.Hostname)
	fmt.Fprintf(&b, "- **Go**: %s\n", s.GoVersion)
	fmt.Fprintf(&b, "- **CPU**: %s (%d cores)\n", s.CPUModel, s.CPUCores)
	if s.RAMTotalBytes > 0 {
		fmt.Fprintf(&b, "- **RAM**: %.1f GB / %.1f GB (%.0f%%)\n",
			float64(s.RAMUsedBytes)/(1<<30),
			float64(s.RAMTotalBytes)/(1<<30),
			s.RAMUsedPct,
		)
	}
	if len(s.GPUs) > 0 {
		b.WriteString("\n## GPU\n")
		for _, g := range s.GPUs {
			fmt.Fprintf(&b, "- %s (Driver %s)\n", g.Name, g.DriverVersion)
		}
	}
	if len(s.Disks) > 0 {
		b.WriteString("\n## Disks\n")
		for _, d := range s.Disks {
			fmt.Fprintf(&b, "- `%s` (%s): %.1f GB / %.1f GB (%.0f%%)\n",
				d.Mount, d.FileSystem,
				float64(d.UsedBytes)/(1<<30),
				float64(d.TotalBytes)/(1<<30),
				d.UsedPct,
			)
		}
	}
	return b.String()
}
