package vllm

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	quietStartLimit          = 10 * time.Minute
	totalStartLimit          = 2 * time.Hour
	startPollInterval        = 100 * time.Millisecond
	startHealthProbeLimit    = 2 * time.Second
	abandonedLoadUnloadLimit = 30 * time.Second
)

type startLimits struct {
	quiet time.Duration
	total time.Duration
}

func defaultStartLimits() startLimits {
	return startLimits{quiet: quietStartLimit, total: totalStartLimit}
}

func (limits startLimits) exceededBy(process *runtimeProcess, started time.Time) string {
	if process.activity.quietFor() > limits.quiet {
		return fmt.Sprintf("wrote nothing new for %s while starting", limits.quiet)
	}
	if time.Since(started) > limits.total {
		return fmt.Sprintf("was not ready after %s", limits.total)
	}
	return ""
}

func (manager *Manager) waitForRuntimeSocket(ctx context.Context, kind RuntimeKind, process *runtimeProcess) (RuntimeStatus, error) {
	defer process.activity.stopWatching()
	started := time.Now()
	ticker := time.NewTicker(startPollInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return RuntimeStatus{}, err
		}
		healthy, err := runtimeSocketHealthy(ctx, process.status.SocketPath)
		if err != nil {
			return RuntimeStatus{}, err
		}
		if healthy {
			return manager.markRuntimeHealthy(kind, process), nil
		}
		if err := manager.runtimeExitWithOutput(kind, process); err != nil {
			return RuntimeStatus{}, err
		}
		if reason := manager.startLimits.exceededBy(process, started); reason != "" {
			return RuntimeStatus{}, withLastOutput(fmt.Sprintf("vLLM %s runtime %s and was stopped", kind, reason), process.logs.String())
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func runtimeSocketHealthy(ctx context.Context, socketPath string) (bool, error) {
	if validatePrivateSocket(socketPath) != nil {
		return false, nil
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		return false, fmt.Errorf("secure vLLM socket: %w", err)
	}
	probeContext, cancel := context.WithTimeout(ctx, startHealthProbeLimit)
	defer cancel()
	return probeRuntimeHealth(probeContext, socketPath) == nil, nil
}

func (manager *Manager) markRuntimeHealthy(kind RuntimeKind, process *runtimeProcess) RuntimeStatus {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if manager.runtimes[kind] == process {
		process.status.Healthy = true
	}
	return process.status
}

func (manager *Manager) runtimeExitWithOutput(kind RuntimeKind, process *runtimeProcess) error {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if manager.runtimes[kind] == process && process.status.Running {
		return nil
	}
	return withLastOutput(fmt.Sprintf("vLLM %s runtime exited before health check succeeded: %s", kind, process.status.Error), process.status.Logs)
}

func withLastOutput(problem string, output string) error {
	if strings.TrimSpace(output) == "" {
		return fmt.Errorf("%s", problem)
	}
	return fmt.Errorf("%s: %s", problem, output)
}

func (manager *Manager) beginLoad(ctx context.Context, kind RuntimeKind) (context.Context, func()) {
	loadContext, cancel := context.WithCancel(ctx)
	load := &pendingLoad{cancel: cancel}
	manager.mu.Lock()
	manager.pendingLoads[kind] = load
	manager.mu.Unlock()
	return loadContext, func() {
		cancel()
		manager.mu.Lock()
		defer manager.mu.Unlock()
		if manager.pendingLoads[kind] == load {
			delete(manager.pendingLoads, kind)
		}
	}
}

type pendingLoad struct {
	cancel context.CancelFunc
}

func (manager *Manager) cancelPendingLoadLocked(kind RuntimeKind) {
	if load := manager.pendingLoads[kind]; load != nil {
		load.cancel()
	}
}
