package agenthealth

import (
	"bufio"
	"encoding/binary"
	"io"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func systemNetwork() ([]string, string) {
	var resolvers []string
	if file, err := os.Open("/etc/resolv.conf"); err == nil {
		resolvers = readResolvers(file)
		file.Close()
	}
	if file, err := os.Open("/proc/net/route"); err == nil {
		defer file.Close()
		return resolvers, readGateway(file)
	}
	return resolvers, ""
}

func readResolvers(input io.Reader) []string {
	var servers []string
	scanner := bufio.NewScanner(input)
	for scanner.Scan() && len(servers) < 3 {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			if addr, err := netip.ParseAddr(fields[1]); err == nil {
				servers = append(servers, addr.String())
			}
		}
	}
	return servers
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
