package agenthealth

import (
	"syscall"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

func filesystemUsage(dir string) (models.AgentHealthDisk, bool) {
	var stats syscall.Statfs_t
	if err := syscall.Statfs(dir, &stats); err != nil || stats.Blocks == 0 {
		return models.AgentHealthDisk{}, false
	}
	size := uint64(stats.Bsize)
	total := stats.Blocks * size
	available := stats.Bavail * size
	return models.AgentHealthDisk{
		Path: dir, Low: float64(stats.Bavail)/float64(stats.Blocks) < 0.10,
		Usage:          &models.AgentHealthUsage{UsedBytes: (stats.Blocks - min(stats.Blocks, stats.Bfree)) * size, TotalBytes: &total},
		AvailableBytes: &available,
	}, true
}
