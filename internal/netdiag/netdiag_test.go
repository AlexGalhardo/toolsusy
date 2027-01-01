package netdiag

import (
	"context"
	"net"
	"testing"
)

func TestValidateHostAndSSRFGuard(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"", "-c", "host with space", "bad$host", "http://example.com"} {
		if _, err := ValidateHost(bad); err == nil {
			t.Errorf("expected ValidateHost(%q) to fail", bad)
		}
	}
	for _, good := range []string{"1.1.1.1", "example.com", "sub.domain.co.uk", "2001:4860:4860::8888"} {
		if _, err := ValidateHost(good); err != nil {
			t.Errorf("expected ValidateHost(%q) to succeed, got %v", good, err)
		}
	}

	ctx := context.Background()
	for _, priv := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "192.168.1.1", "::1"} {
		if _, _, err := ResolveAndGuard(ctx, priv, false); err == nil {
			t.Errorf("expected SSRF guard to block %s", priv)
		}
		if _, _, err := ResolveAndGuard(ctx, priv, true); err != nil {
			t.Errorf("expected local mode to allow %s: %v", priv, err)
		}
	}
}

func TestParsersAndLocalTCPPortProbe(t *testing.T) {
	t.Parallel()

	pingOut := "Reply from 1.1.1.1: bytes=32 time=10ms TTL=56\nReply from 1.1.1.1: bytes=32 time=14ms TTL=56\n"
	pr := parsePingOutput("1.1.1.1", "1.1.1.1", 2.0, 2, pingOut)
	if pr.Received != 2 || pr.LossPct != 0 || pr.MinMs != 10 || pr.MaxMs != 14 || pr.JitterMs != 4 {
		t.Fatalf("unexpected ping parse: %+v", pr)
	}

	traceOut := "  1    <1 ms    <1 ms    <1 ms  192.168.1.1\n  2     9 ms    10 ms    11 ms  1.1.1.1\n"
	hops := parseTracerouteOutput(traceOut)
	if len(hops) != 2 || hops[1].IP != "1.1.1.1" {
		t.Fatalf("unexpected trace parse: %+v", hops)
	}

	procs := parseWindowsTasklistCSV("\"toolsusy.exe\",\"14820\",\"Console\",\"1\",\"42,000 K\"\n")
	ports := parseWindowsNetstat(
		"  TCP    127.0.0.1:8080         0.0.0.0:0              LISTENING       14820\n",
		procs,
	)
	if len(ports) != 1 || ports[0].Port != 8080 || ports[0].Process != "toolsusy.exe" {
		t.Fatalf("unexpected netstat parse: %+v", ports)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port

	res, err := CheckPorts(context.Background(), "127.0.0.1", []int{port}, "tcp", true)
	if err != nil || len(res) != 1 || res[0].Status != "open" {
		t.Fatalf("expected open local TCP port %d, got %+v err=%v", port, res, err)
	}

	darwinArgs := pingArgsForOS("darwin", 4, "1.1.1.1")
	if len(darwinArgs) != 5 || darwinArgs[2] != "-W" || darwinArgs[3] != "2000" {
		t.Fatalf("darwin ping args should use millisecond timeout 2000, got %v", darwinArgs)
	}
	linuxArgs := pingArgsForOS("linux", 4, "1.1.1.1")
	if len(linuxArgs) != 5 || linuxArgs[2] != "-W" || linuxArgs[3] != "2" {
		t.Fatalf("linux ping args should use second timeout 2, got %v", linuxArgs)
	}

	lsofOut := `COMMAND     PID         USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
AirPlay    1360 alexgalhardo    6u  IPv4 0xfdee3392f26e728c      0t0  TCP *:7000 (LISTEN)
AirPlay    1360 alexgalhardo    7u  IPv6 0x5051796783ab2685      0t0  TCP *:7000 (LISTEN)
sharingd   1011 alexgalhardo   12u  IPv6 0xf4bf3703485f0f2c      0t0  UDP *:64420
identitys  1001 alexgalhardo    7u  IPv4 0xf62e98a68f95618e      0t0  UDP *:*
`
	darwinPorts := parseDarwinLsof(lsofOut)
	if len(darwinPorts) != 2 || darwinPorts[0].Port != 7000 || darwinPorts[0].State != "LISTEN" ||
		darwinPorts[1].Port != 64420 || darwinPorts[1].State != "OPEN" {
		t.Fatalf("unexpected darwin lsof parse: %+v", darwinPorts)
	}
}
