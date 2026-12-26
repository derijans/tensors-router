package main

import (
	"context"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendmanagement"
)

const backendOperationStopLimit = 30 * time.Second

func (runtime *serveRuntime) prepareBackendManagement(ctx context.Context) {
	runtime.backendManagement = backendmanagement.New(backendmanagement.Config{
		Settings:    runtime.backendSettings,
		Inventory:   backendinventory.NewStore(runtime.stores.handle.DB(), runtime.stores.handle.Reader()),
		RouterStart: runtime.cfg,
		Logger:      runtime.logger,
	})
	if unavailable := runtime.backendManagement.PrepareStart(ctx); unavailable != nil {
		runtime.startupLogger.Printf("managed backends are not available reason=%v", unavailable)
	}
}

func closeBackendManagement(manager *backendmanagement.Manager) error {
	if manager == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), backendOperationStopLimit)
	defer cancel()
	return manager.Close(ctx)
}
