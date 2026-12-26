package proxy

import (
	"context"
	"errors"

	"tensors-router/internal/backendlaunch"
)

var errSeparateLaunchEnded = errors.New("the outdated separate runtime already stopped")

func separateRuntimesOutdatedAfter(replacementErr error) func(backendlaunch.Drift) bool {
	if replacementErr != nil {
		return func(drift backendlaunch.Drift) bool { return drift.OtherInstallation }
	}
	return func(drift backendlaunch.Drift) bool { return drift.OtherProfile }
}

func (replacer *backendReplacer) unloadOutdatedSeparateRuntimes(backendID string, outdated func(backendlaunch.Drift) bool) {
	for _, runtime := range replacer.deps.separateRuntimesForBackend(backendID) {
		backend, ok := runtime.backend.(replaceableBackend)
		if !ok {
			continue
		}
		replacer.active.Go(func() {
			err := replacer.unloadOnceIdle(runtime, backend, outdated)
			if err != nil && !errors.Is(err, context.Canceled) {
				replacer.logger.Printf("separate runtime was not moved to the current backend runtime=%s error=%v", runtime.name, err)
			}
		})
	}
}

func (replacer *backendReplacer) unloadOnceIdle(runtime *backendRuntime, backend replaceableBackend, outdated func(backendlaunch.Drift) bool) error {
	drift, err := backend.LaunchDrift(replacer.untilDrain)
	if err != nil || !outdated(drift) {
		return err
	}
	err = replacer.deps.unloadRuntimeWhile(replacer.untilDrain, runtime, func(*activeConfigState) error {
		if running, stillRunning := backend.RunningLaunch(); !stillRunning || running != drift.Running {
			return errSeparateLaunchEnded
		}
		return replacer.untilDrain.Err()
	})
	if errors.Is(err, errSeparateLaunchEnded) {
		return nil
	}
	return err
}
