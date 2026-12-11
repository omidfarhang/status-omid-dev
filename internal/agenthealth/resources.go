package agenthealth

import (
	"math"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func pressureFiles(scope, group string) (root, memory, cpu string) {
	if scope == "host" {
		return "/proc/pressure", "memory", "cpu"
	}
	return group, "memory.pressure", "cpu.pressure"
}

func cgroupDirectory() string {
	group, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(group), "\n") {
		if groupPath, ok := strings.CutPrefix(line, "0::"); ok && strings.HasPrefix(groupPath, "/") {
			return path.Join("/sys/fs/cgroup", groupPath)
		}
	}
	return ""
}

type cpuUsageTracker struct {
	at    time.Time
	busy  uint64
	total uint64
}

func (tracker *cpuUsageTracker) observe(now time.Time, busy, total uint64, container bool) *float64 {
	previous := *tracker
	*tracker = cpuUsageTracker{at: now, busy: busy, total: total}
	if previous.at.IsZero() || busy < previous.busy {
		return nil
	}
	elapsed := now.Sub(previous.at)
	if elapsed <= 0 || elapsed > 2*interval {
		return nil
	}
	if container {
		percent := 100 * float64(busy-previous.busy) / (float64(elapsed) / float64(time.Microsecond))
		return &percent
	}
	if total <= previous.total || busy-previous.busy > total-previous.total {
		return nil
	}
	percent := 100 * float64(busy-previous.busy) / float64(total-previous.total)
	return &percent
}

func resourceUsage(scope, group string, now time.Time, tracker *cpuUsageTracker) (*float64, *models.AgentHealthUsage, *models.AgentHealthUsage) {
	var cpu *float64
	if scope == "host" {
		if stat, err := os.ReadFile("/proc/stat"); err == nil {
			if busy, total, ok := hostCPU(string(stat)); ok {
				cpu = tracker.observe(now, busy, total, false)
			}
		}
		mem, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return cpu, nil, nil
		}
		return cpu, hostMemory(string(mem), "MemTotal:", "MemAvailable:"), hostMemory(string(mem), "SwapTotal:", "SwapFree:")
	}
	if group == "" {
		return nil, nil, nil
	}
	if stat, err := os.ReadFile(path.Join(group, "cpu.stat")); err == nil {
		if busy, ok := namedCounter(string(stat), "usage_usec"); ok {
			cpu = tracker.observe(now, busy, 0, true)
		}
	}
	return cpu, cgroupMemory(group, "memory"), cgroupMemory(group, "memory.swap")
}

func hostCPU(stat string) (busy, total uint64, ok bool) {
	line, _, _ := strings.Cut(stat, "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for index, raw := range fields[1:9] {
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		total += value
		if index != 3 && index != 4 {
			busy += value
		}
	}
	return busy, total, true
}

func hostMemory(data, totalKey, freeKey string) *models.AgentHealthUsage {
	total, totalOK := namedCounter(data, totalKey)
	free, freeOK := namedCounter(data, freeKey)
	if !totalOK || !freeOK {
		return nil
	}
	bytes := total * 1024
	return &models.AgentHealthUsage{UsedBytes: (total - min(total, free)) * 1024, TotalBytes: &bytes}
}

func cgroupMemory(group, metric string) *models.AgentHealthUsage {
	read := func(suffix string) (uint64, bool) {
		data, err := os.ReadFile(path.Join(group, metric+suffix))
		if err != nil {
			return 0, false
		}
		n, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
		return n, err == nil
	}
	used, ok := read(".current")
	if !ok {
		return nil
	}
	usage := &models.AgentHealthUsage{UsedBytes: used}
	if limit, ok := read(".max"); ok {
		usage.TotalBytes = &limit
	}
	return usage
}

func namedCounter(data, key string) (uint64, bool) {
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == key {
			n, err := strconv.ParseUint(fields[1], 10, 64)
			return n, err == nil
		}
	}
	return 0, false
}

func pressureAverage(root, file string) (float64, bool) {
	if root == "" {
		return 0, false
	}
	data, err := os.ReadFile(path.Join(root, file))
	if err != nil {
		return 0, false
	}
	return parsePressure(string(data))
}

func parsePressure(data string) (float64, bool) {
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "some" {
			continue
		}
		for _, field := range fields[1:] {
			if raw, ok := strings.CutPrefix(field, "avg60="); ok {
				value, err := strconv.ParseFloat(raw, 64)
				return value, err == nil && !math.IsNaN(value) && value >= 0 && value <= 100
			}
		}
	}
	return 0, false
}
