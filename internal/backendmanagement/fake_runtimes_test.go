package backendmanagement

import (
	"context"
	"slices"
	"sync"

	"tensors-router/internal/backendlaunch"
)

type fakeRuntimes struct {
	selections map[string]*backendlaunch.Selection

	mu         sync.Mutex
	running    map[string][]backendlaunch.Installation
	startError error
	beforeList func()
	untilIdle  <-chan struct{}
	waiting    chan struct{}
}

func (runtimes *fakeRuntimes) ReplaceBackend(ctx context.Context, backendID string, change backendlaunch.Change) error {
	if runtimes.untilIdle != nil {
		close(runtimes.waiting)
		select {
		case <-runtimes.untilIdle:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	return backendlaunch.Replace(context.WithoutCancel(ctx), change, backendlaunch.ProcessSwitch{
		ToCurrentProfile: func(context.Context) error {
			if runtimes.startError != nil {
				return runtimes.startError
			}
			runtimes.start(backendID)
			return nil
		},
		ToPreviousProfile: func(context.Context) error { return nil },
	})
}

func (runtimes *fakeRuntimes) start(backendID string) {
	installation, err := runtimes.selections[backendID].Current()
	if err != nil {
		runtimes.setRunning(backendID)
		return
	}
	runtimes.setRunning(backendID, installation)
}

func (runtimes *fakeRuntimes) setRunning(backendID string, installations ...backendlaunch.Installation) {
	runtimes.mu.Lock()
	defer runtimes.mu.Unlock()
	runtimes.running[backendID] = installations
}

func (runtimes *fakeRuntimes) RunningBackendInstallations(backendID string) []backendlaunch.Installation {
	if runtimes.beforeList != nil {
		runtimes.beforeList()
	}
	runtimes.mu.Lock()
	defer runtimes.mu.Unlock()
	return slices.Clone(runtimes.running[backendID])
}
