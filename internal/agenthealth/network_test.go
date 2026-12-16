package agenthealth

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDetectGateway(t *testing.T) {
	dir := t.TempDir()
	hostRoute := filepath.Join(dir, "host")
	localRoute := filepath.Join(dir, "local")
	if err := os.WriteFile(hostRoute, []byte("eth0 00000000 010200C0 0003 0 0 0 00000000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localRoute, []byte("eth0 00000000 010012AC 0003 0 0 0 00000000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := detectGateway(hostRoute, localRoute, true, readGateway); got != "192.0.2.1" {
		t.Fatalf("container with host route = %q", got)
	}
	missing := filepath.Join(dir, "missing")
	if got := detectGateway(missing, localRoute, true, readGateway); got != "" {
		t.Fatalf("container without host route should not use its bridge gateway: %q", got)
	}
	if got := detectGateway(missing, hostRoute, false, readGateway); got != "192.0.2.1" {
		t.Fatalf("native Linux gateway = %q", got)
	}
}

func TestReadIPv6Gateway(t *testing.T) {
	const zero = "00000000000000000000000000000000"
	const global = "20010db8000000000000000000000001"
	const scoped = "fe800000000000000000000000000001"
	input := strings.Join([]string{
		zero + " 00 " + zero + " 00 " + global + " 00000100 00000000 00000000 00000003 eth0",
		zero + " 00 " + zero + " 00 " + scoped + " 00000020 00000000 00000000 00000003 eth1",
		zero + " 00 " + zero + " 00 " + global + " 00000001 00000000 00000000 00000203 eth2",
		zero + " 00 " + global + " 40 " + global + " 00000001 00000000 00000000 00000003 eth3",
		zero + " 00 " + zero + " 00 " + zero + " 00000001 00000000 00000000 00000003 eth4",
	}, "\n")
	if got := readIPv6Gateway(strings.NewReader(input)); got != "fe80::1%eth1" {
		t.Fatalf("IPv6 gateway = %q", got)
	}
}

func TestReadSystemResolvers(t *testing.T) {
	input := "# managed by system\nnameserver invalid\nnameserver 127.0.0.11 # Docker stub\nnameserver fe80::1%eth0\nnameserver 192.0.2.53\nnameserver 192.0.2.54\n"
	if got := readResolvers(strings.NewReader(input)); !slices.Equal(got, []string{"127.0.0.11", "fe80::1%eth0", "192.0.2.53"}) {
		t.Fatalf("resolvers = %v", got)
	}
	if got := readResolvers(strings.NewReader("search example.test\n")); len(got) != 0 {
		t.Fatalf("expected no detected resolvers, got %v", got)
	}
}

func TestReadSystemGateway(t *testing.T) {
	input := "Iface Destination Gateway Flags RefCnt Use Metric Mask\n" +
		"eth0 00000000 010200C0 0003 0 0 100 00000000\n" +
		"eth1 00000000 0100000A 0003 0 0 20 00000000\n" +
		"eth2 00000000 0101000A 0203 0 0 1 00000000\n" +
		"eth1 0000000A 00000000 0001 0 0 0 00FFFFFF\n"
	if got := readGateway(strings.NewReader(input)); got != "10.0.0.1" {
		t.Fatalf("gateway = %q", got)
	}
	if got := readGateway(strings.NewReader("eth0 00000000 00000000 0001 0 0 0 00000000\n")); got != "" {
		t.Fatalf("expected no detected gateway, got %q", got)
	}
}
