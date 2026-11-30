package probes

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Outcome is the result of a single probe attempt (before retries).
type Outcome struct {
	OK        bool
	LatencyMs int
	Message   string
}

// Runner executes a check of a given type.
type Runner interface {
	Run(ctx context.Context, configJSON string, timeout time.Duration) Outcome
}

// Run executes the probe for type with optional retries.
// Retries means additional attempts after the first (total attempts = retries+1).
func Run(ctx context.Context, checkType, configJSON string, timeoutMs, retries int) Outcome {
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	if retries < 0 {
		retries = 0
	}

	var runner Runner
	switch checkType {
	case "http", "https":
		runner = HTTPRunner{}
	case "tcp":
		runner = TCPRunner{}
	case "icmp":
		runner = ICMPRunner{}
	case "dns":
		runner = DNSRunner{}
	case "ssl":
		runner = SSLRunner{}
	case "agent_reachability":
		runner = AgentReachabilityRunner{}
	case "http_chain":
		runner = ChainRunner{}
	default:
		return Outcome{OK: false, Message: fmt.Sprintf("unsupported check type %q", checkType)}
	}

	var last Outcome
	attempts := retries + 1
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return Outcome{OK: false, Message: err.Error()}
		}
		attemptCtx, cancel := context.WithTimeout(ctx, timeout)
		last = runner.Run(attemptCtx, configJSON, timeout)
		cancel()
		if last.OK {
			return last
		}
	}
	return last
}

func decodeConfig[T any](configJSON string) (T, error) {
	var cfg T
	if configJSON == "" {
		configJSON = "{}"
	}
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return cfg, fmt.Errorf("invalid config json: %w", err)
	}
	return cfg, nil
}
