package sysinfo

import (
	"context"
	"strings"
	"testing"
)

func TestCollectAndFormatMarkdown(t *testing.T) {
	t.Parallel()

	snap := Collect(context.Background())
	if snap.OS == "" || snap.Arch == "" || snap.CPUCores <= 0 {
		t.Fatalf("incomplete system snapshot: %+v", snap)
	}
	md := FormatMarkdown(snap)
	if !strings.Contains(md, "# System Information") || !strings.Contains(md, snap.Arch) {
		t.Fatalf("unexpected markdown report:\n%s", md)
	}
}

func TestParseDarwinDFAndVMStat(t *testing.T) {
	t.Parallel()

	rawDF := `Filesystem     1024-blocks      Used Available Capacity iused     ifree %iused  Mounted on
/dev/disk3s1s1   239362496  13515812  43225552    24%  492852 432255520    0%   /
/dev/disk3s5     239362496 100000000  43225552    42%  123456 432255520    0%   /Volumes/Macintosh HD
`
	disks := parseDFOutput(rawDF, true)
	if len(disks) != 2 {
		t.Fatalf("expected 2 darwin disks, got %d: %+v", len(disks), disks)
	}
	if disks[0].Mount != "/" || disks[0].TotalBytes != 239362496*1024 || disks[0].UsedBytes != 13515812*1024 {
		t.Fatalf("unexpected darwin root disk: %+v", disks[0])
	}
	if disks[1].Mount != "/Volumes/Macintosh HD" {
		t.Fatalf("expected space-preserving mount path, got %q", disks[1].Mount)
	}

	rawVM := `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                     1000.
Pages inactive:                                 2000.
Pages speculative:                               500.
Pages purgeable:                                 500.
`
	total := uint64(8 << 30)
	used, free := parseDarwinVMStat(rawVM, total)
	wantFree := uint64(4000) * 16384
	if free != wantFree || used != total-wantFree {
		t.Fatalf("unexpected vm_stat parse: used=%d free=%d wantFree=%d", used, free, wantFree)
	}
}
