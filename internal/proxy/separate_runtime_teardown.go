package proxy

import (
	"context"

	"tensors-router/internal/unloadpolicy"
)

func (service *Service) teardownSeparateEntries(ctx context.Context, entries []*separateRuntimeEntry) {
	for _, entry := range entries {
		service.teardownSeparateEntry(ctx, entry)
	}
}

func (service *Service) teardownSeparateEntry(ctx context.Context, entry *separateRuntimeEntry) {
	if entry == nil || entry.runtime == nil {
		return
	}
	unlock, err := lockRuntimeForBackendStop(ctx, entry.runtime)
	if err != nil {
		service.logger.Printf("separate runtime teardown could not lock runtime=%s error=%v", entry.runtime.name, err)
		return
	}
	defer unlock()
	if stopper, ok := entry.runtime.backend.(separateStoppableBackend); ok {
		if err := stopper.Stop(ctx); err != nil {
			service.logger.Printf("separate runtime stop failed runtime=%s error=%v", entry.runtime.name, err)
		}
	} else if err := entry.runtime.backend.Unload(ctx); err != nil {
		service.logger.Printf("separate runtime unload failed runtime=%s error=%v", entry.runtime.name, err)
	}
	if releaser, ok := entry.runtime.backend.(separateEndpointReleaser); ok {
		releaser.ReleaseEndpoint()
	}
	service.onRuntimeChanged()
}

func (service *Service) unloadSeparateLane(ctx context.Context, lane string) error {
	if service.separatePool == nil {
		return nil
	}
	var firstErr error
	for _, entry := range service.separatePool.snapshot() {
		if lane != "" && lane != unloadpolicy.All && entry.unloadLaneLabel() != lane {
			continue
		}
		if err := service.unloadRuntime(ctx, entry.runtime); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (service *Service) closeSeparateRuntimes(ctx context.Context) {
	if service.separatePool == nil {
		return
	}
	service.teardownSeparateEntries(ctx, service.separatePool.drain())
}
