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
}
