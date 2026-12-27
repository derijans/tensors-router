package backendmanagement

import (
	"context"
	"errors"
	"fmt"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/backendsettings"
)

func (manager *Manager) PrepareStart(ctx context.Context) (unavailableBackends error) {
	if manager.settings.Decision().Source != backendsettings.SourceDatabase {
		return nil
	}
	manager.cleanUpInterrupted(ctx)
	return manager.selectActiveInstallations(ctx)
}

func (manager *Manager) selectActiveInstallations(ctx context.Context) (unavailableBackends error) {
	for _, kind := range backendkind.All() {
		installation, err := manager.startableInstallation(ctx, kind)
		if err == nil {
			manager.selections[kind.ID].Select(installation)
			continue
		}
		manager.selections[kind.ID].Withhold(err)
		var notInstalled *backendlaunch.NotInstalledError
		if !errors.As(err, &notInstalled) {
			unavailableBackends = errors.Join(unavailableBackends, err)
		}
	}
	return unavailableBackends
}

func (manager *Manager) startableInstallation(ctx context.Context, kind backendkind.Kind) (backendlaunch.Installation, error) {
	active, exists, err := manager.inventory.Read().Active(ctx, kind.ID)
	if err != nil {
		return backendlaunch.Installation{}, fmt.Errorf("read the active %s backend: %w", kind.DisplayName, err)
	}
	if !exists {
		return backendlaunch.Installation{}, &backendlaunch.NotInstalledError{BackendName: kind.DisplayName}
	}
	installation, err := manager.inventory.Read().Installation(ctx, active.InstallationID)
	if err != nil {
		return backendlaunch.Installation{}, fmt.Errorf("read the active %s backend: %w", kind.DisplayName, err)
	}
	if err := manager.requireUsableFiles(ctx, installation); err != nil {
		return backendlaunch.Installation{}, err
	}
	return manager.launchable(installation), nil
}

func (manager *Manager) isSelected(installation backendinventory.Installation) bool {
	selected, err := manager.selections[installation.BackendID].Current()
	return err == nil && selected == manager.launchable(installation)
}

func (manager *Manager) launchable(installation backendinventory.Installation) backendlaunch.Installation {
	return backendlaunch.Installation{ID: installation.ID, BinaryPath: manager.directory.ExecutablePath(installation)}
}

func (manager *Manager) requireUsableFiles(ctx context.Context, installation backendinventory.Installation) error {
	state, err := manager.directory.CheckFiles(ctx, installation)
	if err != nil {
		return fmt.Errorf("the files of %s %s cannot be checked: %w", installation.BackendID, versionLabel(installation), err)
	}
	if err := manager.storeObservedState(ctx, installation, state); err != nil {
		return err
	}
	belongsToTheUser := !installation.Managed() && state == backendinventory.FilesChanged
	if state == backendinventory.FilesReady || belongsToTheUser {
		return nil
	}
	return &UnusableFilesError{Installation: installation, State: state}
}

func (manager *Manager) storeObservedState(ctx context.Context, installation backendinventory.Installation, state backendinventory.FileState) error {
	if state == installation.FileState {
		return nil
	}
	result := backendinventory.ResultFailed
	if state == backendinventory.FilesReady {
		result = backendinventory.ResultSucceeded
	}
	subject := backendinventory.EventSubject{BackendID: installation.BackendID, InstallationID: installation.ID, Action: backendinventory.ActionCheckFiles}
	return manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return errors.Join(
			records.SetFileState(ctx, installation.ID, state),
			records.AddEvent(ctx, subject, result, fmt.Sprintf("files are %s, they were %s", state, installation.FileState)),
		)
	})
}
