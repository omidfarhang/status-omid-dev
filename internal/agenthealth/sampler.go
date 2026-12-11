package agenthealth

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/probes"
)

const interval = 30 * time.Second
const probeTimeout = 5 * time.Second
const sustainedSamples = 5

type Sampler struct {
	dnsName      string
	endpoint     string
	endpointHost string
	gateway      string
	scope        string
	filesystems  []string
	client       *http.Client
	latest       atomic.Pointer[models.AgentHealthSample]
}

func FromEnv(getenv func(string) string) (*Sampler, error) {
	sampler := &Sampler{
		dnsName:  strings.TrimSpace(getenv("STATUS_HEALTH_DNS_NAME")),
		endpoint: strings.TrimSpace(getenv("STATUS_HEALTH_HTTPS_URL")),
		gateway:  strings.TrimSpace(getenv("STATUS_HEALTH_GATEWAY")),
		scope:    strings.TrimSpace(getenv("STATUS_HEALTH_SCOPE")),
	}
	if sampler.endpoint != "" {
		endpoint, err := url.Parse(sampler.endpoint)
		if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil {
			return nil, fmt.Errorf("STATUS_HEALTH_HTTPS_URL must be an HTTPS URL without user info")
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		sampler.endpointHost = endpoint.Host
		transport.DisableKeepAlives = true
		sampler.client = &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	if sampler.dnsName != "" && (net.ParseIP(sampler.dnsName) != nil || strings.Trim(sampler.dnsName, ".") == "" || strings.ContainsAny(sampler.dnsName, " /:")) {
		return nil, fmt.Errorf("STATUS_HEALTH_DNS_NAME must be a hostname")
	}
	if sampler.gateway != "" {
		addr, err := netip.ParseAddr(sampler.gateway)
		if err != nil || !addr.Is4() {
			return nil, fmt.Errorf("STATUS_HEALTH_GATEWAY must be an IPv4 address")
		}
		if sampler.dnsName == "" && sampler.endpoint == "" {
			return nil, fmt.Errorf("STATUS_HEALTH_GATEWAY requires a DNS or HTTPS health check")
		}
	}
	if sampler.scope != "" && sampler.scope != "host" && sampler.scope != "container" {
		return nil, fmt.Errorf("STATUS_HEALTH_SCOPE must be host or container")
	}
	if raw := strings.TrimSpace(getenv("STATUS_HEALTH_FILESYSTEMS")); raw != "" {
		paths := strings.Split(raw, ",")
		if sampler.scope == "" || len(paths) > models.AgentHealthMaxDisks {
			return nil, fmt.Errorf("STATUS_HEALTH_FILESYSTEMS requires a scope and at most %d paths", models.AgentHealthMaxDisks)
		}
		seen := make(map[string]bool)
		for _, entry := range paths {
			dir := path.Clean(strings.TrimSpace(entry))
			if !strings.HasPrefix(dir, "/") || len(dir) > 256 || strings.ContainsFunc(dir, unicode.IsControl) {
				return nil, fmt.Errorf("STATUS_HEALTH_FILESYSTEMS must list absolute paths")
			}
			if !seen[dir] {
				sampler.filesystems = append(sampler.filesystems, dir)
				seen[dir] = true
			}
		}
	}
	if sampler.dnsName == "" && sampler.endpoint == "" && sampler.scope == "" {
		return nil, nil
	}
	return sampler, nil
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
	if s.dnsName != "" {
		probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
		addresses, err := net.DefaultResolver.LookupIPAddr(probeCtx, s.dnsName)
		cancel()
		result := err == nil && len(addresses) > 0
		sample.DNS = &result
	}
	if s.endpoint != "" {
		result := s.httpsOK(ctx)
		sample.HTTPS = &result
	}
	if s.gateway != "" {
		cfg, _ := json.Marshal(probes.ICMPConfig{Host: s.gateway, Count: 1})
		probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
		result := (probes.ICMPRunner{}).Run(probeCtx, string(cfg), probeTimeout).OK
		cancel()
		sample.Gateway = &result
	}
	return sample
}

func (s *Sampler) httpsOK(ctx context.Context) bool {
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(probeCtx, http.MethodGet, s.endpoint, nil)
	if err != nil {
		return false
	}
	response, err := s.client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices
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
