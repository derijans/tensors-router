package backendmanagement

import (
	"context"
	"errors"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendlaunch"
)

func (manager *Manager) Activate(ctx context.Context, backendID string, installationID string) (*Operation, error) {
	var installation backendinventory.Installation
	return manager.begin(task{
		subject: backendinventory.EventSubject{BackendID: backendID, InstallationID: installationID, Action: backendinventory.ActionActivate},
		mayBegin: func() error {
			var err error
			if installation, err = manager.recordedInstallation(ctx, backendID, installationID); err != nil {
				return err
			}
			if !installation.HasFiles() {
				return ErrFilesDeleted
			}
			_, err = manager.connectedRuntimes()
			return err
		},
		run: func(ctx context.Context, operation *Operation) error {
			return manager.activate(ctx, operation, installation)
		},
	})
}

func (manager *Manager) activate(ctx context.Context, operation *Operation, installation backendinventory.Installation) error {
	return manager.recordEvent(ctx, subjectOf(installation, backendinventory.ActionActivate), func(event recordedEvent) error {
		operation.enter(StepVerifying)
		if err := manager.requireUsableFiles(ctx, installation); err != nil {
			return err
		}
		launched := manager.launchable(installation)
		operation.enter(StepTestStart)
		if err := testStart(ctx, installation.BackendID, launched.BinaryPath); err != nil {
			return withRuntimeSteps(err, installation)
		}
		operation.enter(StepWaitingForIdle)
		return manager.replaceRunning(ctx, operation, installation, event)
	})
}

func (manager *Manager) replaceRunning(ctx context.Context, operation *Operation, installation backendinventory.Installation, event recordedEvent) error {
	runtimes, err := manager.connectedRuntimes()
	if err != nil {
		return err
	}
	saveAsActive := func(ctx context.Context) error {
		return manager.inventory.Change(ctx, func(records backendinventory.Records) error {
			return errors.Join(
				forgetCheckOfOtherChannel(ctx, records, installation),
				records.SetActive(ctx, installation.BackendID, installation.ID),
				event.succeed(ctx, records),
			)
		})
	}
	change := backendlaunch.SwitchInstallation(manager.selections[installation.BackendID], manager.launchable(installation), saveAsActive)
	return runtimes.ReplaceBackend(ctx, installation.BackendID, trackedChange{Change: change, operation: operation})
}

type trackedChange struct {
	backendlaunch.Change
	operation *Operation
}

func (change trackedChange) Apply() {
	change.operation.enterUncancellable(StepReplacing)
	change.Change.Apply()
}
