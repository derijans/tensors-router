package main

import (
	"context"

	"tensors-router/internal/kobold"
	"tensors-router/internal/native"
)

func stopKoboldManagers(managers ...*kobold.Manager) func(context.Context) error {
	return func(ctx context.Context) error {
		var firstErr error
		for _, manager := range managers {
			if err := manager.Stop(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		return firstErr
	}
}

// releaseKoboldEndpoints returns dynamically allocated ports to the shared
// allocator. This is distinct from stopKoboldManagers, which also backs the
// family's runtime Stop/StopPrimary hooks (invoked while the router keeps
// running, e.g. from an admin endpoint) — releasing the port there would
// break the sticky-port guarantee across a restart. Call this only from the
// final process shutdown path.
func releaseKoboldEndpoints(managers ...*kobold.Manager) func(context.Context) error {
	return func(context.Context) error {
		for _, manager := range managers {
			manager.ReleaseEndpoint()
		}
		return nil
	}
}

func stopNativeManagers(managers ...*native.Manager) func(context.Context) error {
	return func(ctx context.Context) error {
		var firstErr error
		for _, manager := range managers {
			if err := manager.Unload(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		return firstErr
	}
}

// releaseNativeEndpoints returns dynamically allocated ports to the shared
// allocator. This is distinct from stopNativeManagers, which also backs the
// family's runtime Stop/StopPrimary hooks (invoked while the router keeps
// running, e.g. from an admin endpoint) — releasing the port there would
// break the sticky-port guarantee across a reload. Call this only from the
// final process shutdown path.
func releaseNativeEndpoints(managers ...*native.Manager) func(context.Context) error {
	return func(context.Context) error {
		for _, manager := range managers {
			manager.ReleaseEndpoint()
		}
		return nil
	}
}
