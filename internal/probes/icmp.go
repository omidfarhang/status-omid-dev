package probes

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// ICMPConfig is the JSON config for icmp checks.
type ICMPConfig struct {
	Host  string `json:"host"`
	Count int    `json:"count"`
}

// ICMPRunner probes a host with ICMP echo requests.
type ICMPRunner struct{}

func (ICMPRunner) Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome {
	cfg, err := decodeConfig[ICMPConfig](configJSON)
	if err != nil {
		return Outcome{OK: false, Message: err.Error()}
	}
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" {
		return Outcome{OK: false, Message: "host is required"}
	}
	count := cfg.Count
	if count <= 0 {
		count = 3
	}
	if count > 20 {
		count = 20
	}

	family := "ip4"
	if literal, err := netip.ParseAddr(cfg.Host); err == nil && literal.Is6() && !literal.Is4In6() {
		family = "ip6"
	}
	ipAddr, err := net.ResolveIPAddr(family, cfg.Host)
	if err != nil {
		return Outcome{OK: false, Message: fmt.Sprintf("resolve host: %v", err)}
	}

	c, network, err := openICMPConn(family)
	if err != nil {
		return Outcome{OK: false, Message: icmpPrivilegeMessage(err)}
	}
	defer c.Close()

	perPacket := timeout / time.Duration(count)
	if perPacket < 200*time.Millisecond {
		perPacket = 200 * time.Millisecond
	}

	start := time.Now()
	var lastErr error
	replies := 0
	var lastRTT time.Duration

	for i := 0; i < count; i++ {
		if err := ctx.Err(); err != nil {
			return Outcome{OK: false, LatencyMs: int(time.Since(start).Milliseconds()), Message: err.Error()}
		}
		rtt, err := pingOnce(ctx, c, network, ipAddr, i+1, perPacket)
		if err != nil {
			lastErr = err
			continue
		}
		replies++
		lastRTT = rtt
	}

	latency := int(time.Since(start).Milliseconds())
	if replies == 0 {
		msg := "no ICMP reply"
		if lastErr != nil {
			msg = icmpPrivilegeMessage(lastErr)
		}
		return Outcome{OK: false, LatencyMs: latency, Message: msg}
	}
	return Outcome{
		OK:        true,
		LatencyMs: int(lastRTT.Milliseconds()),
		Message:   fmt.Sprintf("icmp %s: %d/%d replies", cfg.Host, replies, count),
	}
}

func openICMPConn(family string) (*icmp.PacketConn, string, error) {
	if family == "ip6" {
		if conn, err := icmp.ListenPacket("udp6", "::"); err == nil {
			return conn, "udp6", nil
		}
		conn, err := icmp.ListenPacket("ip6:ipv6-icmp", "::")
		return conn, "ip6:ipv6-icmp", err
	}
	// Prefer unprivileged ICMP (udp4) so CAP_NET_RAW is not always required on Linux.
	if c, err := icmp.ListenPacket("udp4", "0.0.0.0"); err == nil {
		return c, "udp4", nil
	}
	c, err := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if err != nil {
		return nil, "", err
	}
	return c, "ip4:icmp", nil
}

func pingOnce(ctx context.Context, c *icmp.PacketConn, network string, dst *net.IPAddr, seq int, timeout time.Duration) (time.Duration, error) {
	protocol := 1
	var request, reply icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply
	if network == "udp6" || network == "ip6:ipv6-icmp" {
		protocol, request, reply = 58, ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply
	}
	msg := icmp.Message{
		Type: request,
		Code: 0,
		Body: &icmp.Echo{
			ID:   os.Getpid() & 0xffff,
			Seq:  seq,
			Data: []byte("status-omid-dev"),
		},
	}
	wb, err := msg.Marshal(nil)
	if err != nil {
		return 0, err
	}

	var writeAddr net.Addr = dst
	if network == "udp4" || network == "udp6" {
		writeAddr = &net.UDPAddr{IP: dst.IP, Zone: dst.Zone}
	}

	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = c.SetDeadline(deadline)

	start := time.Now()
	if _, err := c.WriteTo(wb, writeAddr); err != nil {
		return 0, err
	}

	rb := make([]byte, 1500)
	for {
		n, peer, err := c.ReadFrom(rb)
		if err != nil {
			return 0, err
		}
		rm, err := icmp.ParseMessage(protocol, rb[:n])
		if err != nil {
			continue
		}
		if rm.Type != reply {
			continue
		}
		echo, ok := rm.Body.(*icmp.Echo)
		if !ok || echo.Seq != seq {
			continue
		}
		_ = peer
		return time.Since(start), nil
	}
}

func icmpPrivilegeMessage(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "permission") ||
		strings.Contains(lower, "operation not permitted") ||
		strings.Contains(lower, "not permitted") {
		return "ICMP failed: missing CAP_NET_RAW (try: setcap cap_net_raw+ep on the agent binary); other check types are unaffected"
	}
	return msg
}
