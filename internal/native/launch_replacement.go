package native

import (
	"context"

	"tensors-router/internal/backendlaunch"
)

func (manager *Manager) ReplaceLaunchProfile(ctx context.Context, change backendlaunch.Change) error {
	if err := manager.lifecycle.Lock(ctx); err != nil {
		return err
	}
	defer manager.lifecycle.Unlock()

	stopProcess := func(ctx context.Context) error {
		manager.currentFilename = ""
		return manager.stopLocked(ctx)
	}
	return backendlaunch.Replace(ctx, change, backendlaunch.ProcessSwitch{
		ToCurrentProfile:  stopProcess,
		ToPreviousProfile: stopProcess,
	})
}

func (manager *Manager) RunningLaunch() (backendlaunch.Running, bool) {
	return manager.launch.Running()
}

func (manager *Manager) LaunchDrift(ctx context.Context) (backendlaunch.Drift, error) {
	if err := manager.lifecycle.Lock(ctx); err != nil {
		return backendlaunch.Drift{}, err
	}
	defer manager.lifecycle.Unlock()

	current, err := manager.currentLaunchProfile()
	if err != nil {
		return backendlaunch.Drift{}, err
	}
	return manager.launch.DriftFrom(current), nil
}
