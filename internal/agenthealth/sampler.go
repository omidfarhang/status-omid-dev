package agenthealth

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/probes"
)

const interval = models.AgentHealthSampleInterval
const probeTimeout = 5 * time.Second
const sustainedSamples = 5

type Sampler struct {
	dnsName      string
	dnsResolver  string
	discover     bool
	endpoint     string
	endpointHost string
	gateway      string
	scope        string
	filesystems  []string
	client       *http.Client
	latest       atomic.Pointer[models.AgentHealthSample]
	revision     string
}

func FromEnv(getenv func(string) string) (*Sampler, error) {
	rawPaths := strings.TrimSpace(getenv("STATUS_HEALTH_FILESYSTEMS"))
	var paths []string
	if rawPaths != "" {
		paths = strings.Split(rawPaths, ",")
	}
	cfg, err := NormalizeConfig(models.AgentHealthConfig{
		DNSName: getenv("STATUS_HEALTH_DNS_NAME"), HTTPSURL: getenv("STATUS_HEALTH_HTTPS_URL"),
		Gateway: getenv("STATUS_HEALTH_GATEWAY"), Scope: getenv("STATUS_HEALTH_SCOPE"), Filesystems: paths,
	})
	if err != nil {
		return nil, err
	}
	return NewSampler(cfg), nil
}

func NewSampler(cfg models.AgentHealthConfig) *Sampler {
	if cfg.DNSName == "" && cfg.HTTPSURL == "" && cfg.Scope == "" {
		return nil
	}
	sampler := &Sampler{
		dnsName: cfg.DNSName, dnsResolver: cfg.DNSResolver, endpoint: cfg.HTTPSURL, gateway: cfg.Gateway, scope: cfg.Scope,
		filesystems: cfg.Filesystems, revision: cfg.Revision,
	}
	if sampler.endpoint != "" {
		endpoint, _ := url.Parse(sampler.endpoint)
		transport := http.DefaultTransport.(*http.Transport).Clone()
		sampler.endpointHost = endpoint.Host
		transport.DisableKeepAlives = true
		sampler.client = &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return sampler
}

func NormalizeConfig(cfg models.AgentHealthConfig) (models.AgentHealthConfig, error) {
	cfg.DNSName = strings.TrimSpace(cfg.DNSName)
	cfg.DNSResolver = strings.TrimSpace(cfg.DNSResolver)
	if cfg.DNSResolver != "" {
		if _, err := netip.ParseAddr(cfg.DNSResolver); err != nil {
			return cfg, fmt.Errorf("health DNS resolver must be an IP address")
		}
	}
	cfg.HTTPSURL = strings.TrimSpace(cfg.HTTPSURL)
	cfg.Gateway = strings.TrimSpace(cfg.Gateway)
	cfg.Scope = strings.TrimSpace(cfg.Scope)
	if cfg.HTTPSURL != "" {
		endpoint, err := url.Parse(cfg.HTTPSURL)
		if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil ||
			len(endpoint.Host) > 256 || len(cfg.HTTPSURL) > 2048 {
			return cfg, fmt.Errorf("health endpoint must be an HTTPS URL without user info")
		}
	}
	if cfg.DNSName != "" && (len(cfg.DNSName) > 253 || net.ParseIP(cfg.DNSName) != nil || strings.Trim(cfg.DNSName, ".") == "" ||
		strings.ContainsAny(cfg.DNSName, " /:") || strings.ContainsFunc(cfg.DNSName, unicode.IsControl)) {
		return cfg, fmt.Errorf("health DNS target must be a hostname")
	}
	if cfg.Gateway != "" {
		addr, err := netip.ParseAddr(cfg.Gateway)
		if err != nil || len(cfg.Gateway) > 256 || strings.ContainsFunc(cfg.Gateway, unicode.IsControl) {
			return cfg, fmt.Errorf("health gateway must be an IPv4 or IPv6 address")
		}
		if addr.Is6() && addr.IsLinkLocalUnicast() && addr.Zone() == "" {
			return cfg, fmt.Errorf("a link-local IPv6 health gateway requires an interface, e.g. fe80::1%%eth0")
		}
		cfg.Gateway = addr.Unmap().String()
	}
	if cfg.Scope != "" && cfg.Scope != "host" && cfg.Scope != "container" {
		return cfg, fmt.Errorf("health resource scope must be host or container")
	}
	if len(cfg.Filesystems) > 0 && (cfg.Scope == "" || len(cfg.Filesystems) > models.AgentHealthMaxDisks) {
		return cfg, fmt.Errorf("health filesystems require a resource scope and at most %d paths", models.AgentHealthMaxDisks)
	}
	paths := make([]string, 0, len(cfg.Filesystems))
	seen := make(map[string]bool)
	for _, entry := range cfg.Filesystems {
		dir := path.Clean(strings.TrimSpace(entry))
		if !strings.HasPrefix(dir, "/") || len(dir) > 256 || strings.ContainsFunc(dir, unicode.IsControl) {
			return cfg, fmt.Errorf("health filesystems must use absolute paths")
		}
		if !seen[dir] {
			paths = append(paths, dir)
			seen[dir] = true
		}
	}
	cfg.Filesystems = paths
	return cfg, nil
}

func (s *Sampler) Latest() *models.AgentHealthSample {
	if s == nil {
		return nil
	}
	return s.latest.Load()
}

func (s *Sampler) Run(ctx context.Context, publish func(*models.AgentHealthSample)) {
	if s == nil {
		return
	}
	var memory, cpu sustained
	var cpuUsage cpuUsageTracker
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		sample := s.sample(ctx, time.Now(), &memory, &cpu, &cpuUsage)
		if ctx.Err() != nil {
			return
		}
		s.latest.Store(sample)
		if publish != nil {
			publish(sample)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Sampler) sample(ctx context.Context, now time.Time, memoryState, cpuState *sustained, cpuUsage *cpuUsageTracker) *models.AgentHealthSample {
	sample := &models.AgentHealthSample{
		SampledAt: now.UTC(), Scope: s.scope, DNSName: s.dnsName,
		HTTPSHost: s.endpointHost, GatewayAddress: s.gateway,
		ConfigRevision: s.revision,
	}
	resolver := net.DefaultResolver
	canPingIPv6 := false
	if s.discover {
		servers, upstreams, hostResolvers, gateway, ipv6Gateway, ipv6Reachable := systemNetwork()
		if s.dnsResolver != "" {
			servers = []string{s.dnsResolver}
			upstreams = nil
			resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(s.dnsResolver, "53"))
			}}
		}
		sample.DNSResolvers = servers
		sample.DNSUpstreams = upstreams
		sample.HostDNSResolvers = hostResolvers
		if sample.GatewayAddress == "" {
			sample.GatewayAddress = gateway
			sample.GatewayIPv6Address = ipv6Gateway
			canPingIPv6 = ipv6Reachable
		}
	}
	for _, dir := range s.filesystems {
		if disk, ok := filesystemUsage(dir); ok {
			sample.Disks = append(sample.Disks, disk)
		}
	}
	if s.scope != "" {
		group := ""
		if s.scope == "container" {
			group = cgroupDirectory()
		}
		root, memoryFile, cpuFile := pressureFiles(s.scope, group)
		memory, memoryOK := pressureAverage(root, memoryFile)
		cpu, cpuOK := pressureAverage(root, cpuFile)
		if memoryOK {
			sample.MemoryPressure = &memory
		}
		if cpuOK {
			sample.CPUPressure = &cpu
		}
		sample.Memory = memoryState.observe(now, memory >= 10, memoryOK)
		sample.CPU = cpuState.observe(now, cpu >= 20, cpuOK)
		sample.CPUPercent, sample.RAM, sample.Swap = resourceUsage(s.scope, group, now, cpuUsage)
	}
	if s.dnsName != "" && (!s.discover || len(sample.DNSResolvers) > 0) {
		probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
		start := time.Now()
		addresses, err := resolver.LookupIP(probeCtx, "ip4", s.dnsName)
		latency := int(time.Since(start).Milliseconds())
		cancel()
		result := err == nil && len(addresses) > 0
		sample.DNS = &result
		if result {
			sample.DNSLatencyMs = &latency
		} else {
			sample.DNSFailure = probeFailure(err, models.AgentProbeDNS)
			if err == nil {
				sample.DNSFailure = models.AgentProbeNoAddress
			}
		}
	}
	if s.endpoint != "" {
		start := time.Now()
		failure, status := s.httpsResult(ctx)
		result := failure == ""
		sample.HTTPS = &result
		sample.HTTPSFailure, sample.HTTPSStatus = failure, status
		if result {
			latency := int(time.Since(start).Milliseconds())
			sample.HTTPSLatencyMs = &latency
		}
	}
	if sample.GatewayAddress != "" {
		sample.Gateway, sample.GatewayFailure, sample.GatewayLatencyMs = pingGateway(ctx, sample.GatewayAddress)
	}
	if sample.GatewayIPv6Address != "" && canPingIPv6 {
		sample.GatewayIPv6, sample.GatewayIPv6Failure, sample.GatewayIPv6LatencyMs = pingGateway(ctx, sample.GatewayIPv6Address)
	}
	return sample
}

func pingGateway(ctx context.Context, address string) (*bool, models.AgentProbeFailure, *int) {
	cfg, _ := json.Marshal(probes.ICMPConfig{Host: address, Count: 1})
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	outcome := (probes.ICMPRunner{}).Run(probeCtx, string(cfg), probeTimeout)
	result := outcome.OK
	if result {
		return &result, "", &outcome.LatencyMs
	}
	switch message := strings.ToLower(outcome.Message); {
	case strings.Contains(message, "cap_net_raw"):
		return &result, models.AgentProbePermission, nil
	case strings.Contains(message, "unreachable"):
		return &result, models.AgentProbeUnreachable, nil
	case strings.Contains(message, "timeout") || strings.Contains(message, "deadline") || message == "no icmp reply":
		return &result, models.AgentProbeNoReply, nil
	default:
		return &result, models.AgentProbeConnection, nil
	}
}

func (s *Sampler) httpsResult(ctx context.Context) (models.AgentProbeFailure, int) {
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(probeCtx, http.MethodGet, s.endpoint, nil)
	if err != nil {
		return models.AgentProbeConnection, 0
	}
	response, err := s.client.Do(request)
	if err != nil {
		return probeFailure(err, models.AgentProbeConnection), 0
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return models.AgentProbeHTTPStatus, response.StatusCode
	}
	return "", 0
}

func probeFailure(err error, fallback models.AgentProbeFailure) models.AgentProbeFailure {
	var timeout net.Error
	var dns *net.DNSError
	var certificate *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var alert tls.AlertError
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()):
		return models.AgentProbeTimeout
	case errors.As(err, &dns):
		if dns.IsNotFound {
			return models.AgentProbeNameMissing
		}
		return models.AgentProbeDNS
	case errors.As(err, &certificate), errors.As(err, &record), errors.As(err, &alert):
		return models.AgentProbeTLS
	case errors.Is(err, syscall.ECONNREFUSED):
		return models.AgentProbeRefused
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return models.AgentProbeUnreachable
	default:
		return fallback
	}
}

type sustained struct {
	last  time.Time
	count int
}

func (s *sustained) observe(now time.Time, high, available bool) *bool {
	if !available || !high || now.Sub(s.last) > 2*interval {
		s.count = 0
	}
	s.last = now
	if !available {
		return nil
	}
	if high {
		s.count++
		if s.count < sustainedSamples {
			return nil
		}
	}
	return &high
}
