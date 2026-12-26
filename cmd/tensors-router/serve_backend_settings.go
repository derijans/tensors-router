package main

import (
	"context"

	"tensors-router/internal/backendsettings"
	routerupdate "tensors-router/internal/update"
)

func (runtime *serveRuntime) applyBackendSettings(ctx context.Context) error {
	store := backendsettings.NewStore(runtime.stores.handle.DB(), runtime.stores.handle.Reader())
	settings, err := backendsettings.Open(ctx, store, runtime.cfg)
	if err != nil {
		return err
	}
	runtime.backendSettings = settings
	runtime.cfg = settings.Effective()
	decision := settings.Decision()
	runtime.startupLogger.Printf("backend settings source=%s reason=%s backend=%s", decision.Source, decision.Reason, runtime.cfg.Backend.Mode)
	return nil
}

func (runtime *serveRuntime) updateBackendsOfConfigFile(ctx context.Context) error {
	if runtime.backendSettings.Decision().Source != backendsettings.SourceConfigFile {
		return nil
	}
	return routerupdate.NewManager(runtime.cfg).Ensure(ctx)
}
