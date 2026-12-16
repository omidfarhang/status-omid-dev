package agenthealth

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

const hostRouteFile = "/run/status-host-route"
const hostIPv6RouteFile = "/run/status-host-ipv6-route"
const localIPv6RouteFile = "/proc/net/ipv6_route"

func systemNetwork() ([]string, []string, string, string, bool) {
	var resolvers, upstreams []string
	if file, err := os.Open("/etc/resolv.conf"); err == nil {
		resolvers, upstreams = readResolvers(file)
		file.Close()
	}
	container := containerNetwork()
	ipv4 := detectGateway(hostRouteFile, "/proc/net/route", container, readGateway)
	ipv6 := detectGateway(hostIPv6RouteFile, localIPv6RouteFile, container, readIPv6Gateway)
	address, _ := netip.ParseAddr(ipv6)
	canPingIPv6 := !container || !address.IsLinkLocalUnicast() ||
		ipv6 == detectGateway(localIPv6RouteFile, "", true, readIPv6Gateway)
	return resolvers, upstreams, ipv4, ipv6, canPingIPv6
}

func containerNetwork() bool {
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

func detectGateway(hostRoute, localRoute string, container bool, parse func(io.Reader) string) string {
	file, err := os.Open(hostRoute)
	if err != nil && !container {
		file, err = os.Open(localRoute)
	}
	if err != nil {
		return ""
	}
	defer file.Close()
	return parse(file)
}

func readResolvers(input io.Reader) ([]string, []string) {
	var servers, upstreams []string
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		raw := strings.TrimSpace(scanner.Text())
		if comment, ok := strings.CutPrefix(raw, "# ExtServers: ["); ok {
			if entries, ok := strings.CutSuffix(comment, "]"); ok {
				for _, entry := range strings.Fields(entries) {
					if len(upstreams) == models.AgentHealthMaxDNSUpstreams {
						break
					}
					if host, ok := strings.CutPrefix(entry, "host("); ok {
						entry, _ = strings.CutSuffix(host, ")")
					}
					if addr, err := netip.ParseAddr(entry); err == nil && !slices.Contains(upstreams, addr.String()) {
						upstreams = append(upstreams, addr.String())
					}
				}
			}
			continue
		}
		line, _, _ := strings.Cut(raw, "#")
		fields := strings.Fields(line)
		if len(servers) < 3 && len(fields) >= 2 && fields[0] == "nameserver" {
			if addr, err := netip.ParseAddr(fields[1]); err == nil {
				servers = append(servers, addr.String())
			}
		}
	}
	if !slices.Contains(servers, "127.0.0.11") {
		upstreams = nil
	}
	return servers, upstreams
}

func readGateway(input io.Reader) string {
	var gateway string
	bestMetric := ^uint64(0)
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, flagsErr := strconv.ParseUint(fields[3], 16, 32)
		metric, metricErr := strconv.ParseUint(fields[6], 10, 32)
		address, addressErr := strconv.ParseUint(fields[2], 16, 32)
		if flagsErr != nil || metricErr != nil || addressErr != nil || flags&3 != 3 || flags&0x200 != 0 || address == 0 || metric >= bestMetric {
			continue
		}
		var octets [4]byte
		binary.LittleEndian.PutUint32(octets[:], uint32(address))
		gateway = netip.AddrFrom4(octets).String()
		bestMetric = metric
	}
	return gateway
}

func readIPv6Gateway(input io.Reader) string {
	const zeroAddress = "00000000000000000000000000000000"
	var gateway netip.Addr
	bestMetric := ^uint64(0)
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 10 || fields[0] != zeroAddress || fields[1] != "00" ||
			fields[2] != zeroAddress || fields[3] != "00" || len(fields[4]) != 32 {
			continue
		}
		metric, metricErr := strconv.ParseUint(fields[5], 16, 32)
		flags, flagsErr := strconv.ParseUint(fields[8], 16, 32)
		if metricErr != nil || flagsErr != nil || flags&3 != 3 || flags&0x200 != 0 || metric >= bestMetric {
			continue
		}
		var octets [16]byte
		if _, err := hex.Decode(octets[:], []byte(fields[4])); err != nil {
			continue
		}
		address := netip.AddrFrom16(octets)
		if address.IsUnspecified() || address.IsMulticast() {
			continue
		}
		if address.IsLinkLocalUnicast() {
			address = address.WithZone(fields[9])
		}
		gateway, bestMetric = address, metric
	}
	if !gateway.IsValid() {
		return ""
	}
	return gateway.String()
}
