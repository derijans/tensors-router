package backendmanagement

import (
	"context"
	"errors"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendsettings"
)

type SettingsRequest struct {
	Values   backendsettings.Values
	ApplyNow bool
}

type SettingsResult struct {
	backendsettings.Outcome
	Operations []*Operation
}

func (manager *Manager) ChangeSettings(ctx context.Context, request SettingsRequest) (SettingsResult, error) {
	if err := manager.requireEnabled(); err != nil {
		return SettingsResult{}, err
	}
	if len(request.Values) == 0 {
		return SettingsResult{}, invalidRequest("no backend setting was given")
	}
	restarts, err := manager.reserveRestarts(request)
	if err != nil {
		return SettingsResult{}, err
	}
	change, err := manager.settings.ChangeReversibly(ctx, request.Values)
	if err != nil {
		manager.discardAll(restarts)
		return SettingsResult{}, err
	}
	for _, restart := range restarts {
		manager.launch(restart, func(ctx context.Context) error {
			return manager.applySettings(ctx, restart, change)
		})
	}
	return SettingsResult{Outcome: change.Outcome, Operations: restarts}, nil
}

func (manager *Manager) reserveRestarts(request SettingsRequest) ([]*Operation, error) {
	if !request.ApplyNow {
		return nil, nil
	}
	if _, err := manager.connectedRuntimes(); err != nil {
		return nil, err
	}
	var restarts []*Operation
	for _, backendID := range backendsettings.BackendsRestartedFor(request.Values) {
		restart, err := manager.operations.reserve(backendinventory.EventSubject{BackendID: backendID, Action: backendinventory.ActionApplySettings})
		if err != nil {
			manager.discardAll(restarts)
			return nil, err
		}
		restarts = append(restarts, restart)
	}
	return restarts, nil
}

func (manager *Manager) discardAll(operations []*Operation) {
	for _, operation := range operations {
		manager.operations.discard(operation)
	}
}

func (manager *Manager) applySettings(ctx context.Context, operation *Operation, change *backendsettings.ReversibleChange) error {
	subject := operation.subject()
	return manager.recordEvent(ctx, subject, func(event recordedEvent) error {
		runtimes, err := manager.connectedRuntimes()
		if err != nil {
			return err
		}
		operation.enter(StepWaitingForIdle)
		restart := &settingsRestart{manager: manager, backendID: subject.BackendID, change: change, event: event}
		err = runtimes.ReplaceBackend(ctx, subject.BackendID, trackedChange{Change: restart, operation: operation})
		if err != nil && !restart.reverted {
			return errors.Join(errSettingsApplyLater, err)
		}
		return err
	})
}

type settingsRestart struct {
	manager   *Manager
	backendID string
	change    *backendsettings.ReversibleChange
	event     recordedEvent
	reverted  bool
}

func (restart *settingsRestart) Apply() {}

func (restart *settingsRestart) Commit(ctx context.Context) error {
	return restart.manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return restart.event.succeed(ctx, records)
	})
}

func (restart *settingsRestart) Revert(ctx context.Context) error {
	restart.reverted = true
	return restart.change.UndoFor(ctx, restart.backendID)
}
