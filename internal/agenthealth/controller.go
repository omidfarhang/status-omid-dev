package agenthealth

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

type Controller struct {
	Context         context.Context
	Fallback        *Sampler
	DefaultHTTPSURL string
	Publish         func(context.Context, *models.AgentHealthSample)

	mu     sync.Mutex
	cancel context.CancelFunc
	key    string
	latest atomic.Pointer[Sampler]
}

func (controller *Controller) Apply(config *models.AgentHealthConfig) error {
	controller.mu.Lock()
	defer controller.mu.Unlock()
	var key string
	if config != nil {
		key = config.Revision + "\x00" + config.DefaultHTTPSURL
	}
	if controller.cancel != nil && controller.key == key {
		return nil
	}
	sampler := controller.Fallback
	if config != nil {
		normalized, err := NormalizeConfig(*config)
		if err != nil {
			return err
		}
		if normalized.DNSName == "" {
			normalized.DNSName = "www.google.com"
		}
		if normalized.HTTPSURL == "" {
			for _, candidate := range []string{controller.DefaultHTTPSURL, normalized.DefaultHTTPSURL} {
				if candidate == "" {
					continue
				}
				if endpoint, err := NormalizeConfig(models.AgentHealthConfig{HTTPSURL: candidate}); err == nil {
					normalized.HTTPSURL = endpoint.HTTPSURL
					break
				}
			}
		}
		sampler = NewSampler(normalized)
		sampler.discover = true
		sampler.dnsFallback = normalized.DNSResolver
	}
	if controller.cancel != nil {
		controller.cancel()
	}
	ctx, cancel := context.WithCancel(controller.Context)
	controller.cancel = cancel
	controller.key = key
	controller.latest.Store(sampler)
	if sampler != nil {
		go sampler.Run(ctx, func(sample *models.AgentHealthSample) {
			if controller.Publish != nil {
				controller.Publish(ctx, sample)
			}
		})
	}
	return nil
}

func (controller *Controller) Latest() *models.AgentHealthSample {
	return controller.latest.Load().Latest()
}
