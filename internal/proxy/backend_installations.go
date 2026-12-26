package proxy

import (
	"context"
	"fmt"
	"slices"

	"tensors-router/internal/backendlaunch"
)

type BackendInstallationSource interface {
	Current() (backendlaunch.Installation, error)
}

func (service *Service) ReplaceBackend(ctx context.Context, backendID string, change backendlaunch.Change) error {
	return service.backendReplacer.replace(ctx, backendID, change)
}

func (service *Service) RunningBackendInstallations(backendID string) []backendlaunch.Installation {
	var installations []backendlaunch.Installation
	for _, binding := range service.runtimeBindings() {
		backend, ok := binding.runtime.backend.(replaceableBackend)
		if !ok || binding.backendID != backendID {
			continue
		}
		if running, isRunning := backend.RunningLaunch(); isRunning && !slices.Contains(installations, running.Installation) {
			installations = append(installations, running.Installation)
		}
	}
	return installations
}

func (service *Service) backendBinaryPath(backendID string) string {
	source, selectable := service.backendInstallations[backendID]
	if !selectable {
		return service.backendBinaryPaths[backendID]
	}
	installation, err := source.Current()
	if err != nil {
		return ""
	}
	return installation.BinaryPath
}

func (service *Service) sharedRuntimeForBackend(backendID string) (*backendRuntime, error) {
	for _, binding := range service.sharedRuntimeBindings() {
		if binding.backendID == backendID {
			return binding.runtime, nil
		}
	}
	return nil, fmt.Errorf("backend %q is not configured on this node", backendID)
}

func (service *Service) separateRuntimesForBackend(backendID string) []*backendRuntime {
	var runtimes []*backendRuntime
	for _, binding := range service.separateRuntimeBindings(nil) {
		if binding.backendID == backendID {
			runtimes = append(runtimes, binding.runtime)
		}
	}
	return runtimes
}
