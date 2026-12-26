package kobold

import (
	"context"

	"tensors-router/internal/backendlaunch"
)

func (manager *Manager) ReplaceLaunchProfile(ctx context.Context, change backendlaunch.Change) error {
	if err := manager.lifecycle.Lock(ctx); err != nil {
		return err
	}
	defer manager.lifecycle.Unlock()

	previous, running := manager.launch.Profile()
	return backendlaunch.Replace(ctx, change, backendlaunch.ProcessSwitch{
		ToCurrentProfile: func(ctx context.Context) error {
			if !running {
				return nil
			}
			if err := manager.stopLocked(ctx); err != nil {
				return err
			}
			return manager.startLocked(ctx)
		},
		ToPreviousProfile: func(ctx context.Context) error {
			if !running {
				return nil
			}
			if err := manager.stopLocked(ctx); err != nil {
				return err
			}
			return manager.startProfileLocked(ctx, previous)
		},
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
