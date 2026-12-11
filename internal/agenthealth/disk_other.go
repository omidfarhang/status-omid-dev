//go:build !linux

package agenthealth

import "github.com/omidfarhang/status-omid-dev/internal/models"

func filesystemUsage(string) (models.AgentHealthDisk, bool) {
	return models.AgentHealthDisk{}, false
}
