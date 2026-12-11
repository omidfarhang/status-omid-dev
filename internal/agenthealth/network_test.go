package agenthealth

import (
	"slices"
	"strings"
	"testing"
)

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
