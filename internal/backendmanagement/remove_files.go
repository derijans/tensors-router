package backendmanagement

import (
	"context"
	"errors"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendlaunch"
)

func subjectOf(installation backendinventory.Installation, action backendinventory.Action) backendinventory.EventSubject {
	return backendinventory.EventSubject{BackendID: installation.BackendID, InstallationID: installation.ID, Action: action}
}

func (manager *Manager) recordedInstallation(ctx context.Context, backendID string, installationID string) (backendinventory.Installation, error) {
	installation, err := manager.inventory.Read().Installation(ctx, installationID)
	if err != nil {
		return backendinventory.Installation{}, err
	}
	if installation.BackendID != backendID {
		return backendinventory.Installation{}, backendinventory.ErrUnknownInstallation
	}
	return installation, nil
}

func (manager *Manager) DeleteFiles(ctx context.Context, backendID string, installationID string) (*Operation, error) {
	var installation backendinventory.Installation
	return manager.begin(task{
		subject: backendinventory.EventSubject{BackendID: backendID, InstallationID: installationID, Action: backendinventory.ActionDeleteFiles},
		mayBegin: func() error {
			var err error
			if installation, err = manager.recordedInstallation(ctx, backendID, installationID); err != nil {
				return err
			}
			return manager.requireDeletable(ctx, installation)
		},
		run: func(ctx context.Context, operation *Operation) error {
			operation.enterUncancellable(StepDeleting)
			return manager.recordEvent(context.WithoutCancel(ctx), subjectOf(installation, backendinventory.ActionDeleteFiles), func(event recordedEvent) error {
				return manager.deleteFiles(context.WithoutCancel(ctx), installation, event)
			})
		},
	})
}

func (manager *Manager) requireDeletable(ctx context.Context, installation backendinventory.Installation) error {
	if !installation.Managed() {
		return ErrNotManaged
	}
	if installation.FileState == backendinventory.FilesDeleted {
		return ErrFilesDeleted
	}
	if err := manager.requireInactive(ctx, installation); err != nil {
		return err
	}
	return manager.requireUnused(installation)
}

func (manager *Manager) requireInactive(ctx context.Context, installation backendinventory.Installation) error {
	active, exists, err := manager.inventory.Read().Active(ctx, installation.BackendID)
	if err != nil || !exists {
		return err
	}
	selected, err := manager.inventory.Read().Installation(ctx, active.InstallationID)
	if err != nil {
		return err
	}
	if manager.isLaunchedFrom(manager.launchable(selected), installation) {
		return ErrInstallationActive
	}
	return nil
}

func (manager *Manager) requireUnused(installation backendinventory.Installation) error {
	runtimes, err := manager.connectedRuntimes()
	if err != nil {
		return err
	}
	for _, running := range runtimes.RunningBackendInstallations(installation.BackendID) {
		if manager.isLaunchedFrom(running, installation) {
			return ErrInstallationInUse
		}
	}
	return nil
}

func (manager *Manager) isLaunchedFrom(running backendlaunch.Installation, installation backendinventory.Installation) bool {
	return running.ID == installation.ID || samePath(running.BinaryPath, manager.directory.ExecutablePath(installation))
}

func (manager *Manager) deleteFiles(ctx context.Context, installation backendinventory.Installation, event recordedEvent) error {
	folders, err := manager.directory.Create()
	if err != nil {
		return err
	}
	defer folders.Close()
	if err := manager.setFileState(ctx, installation, backendinventory.FilesDeleting); err != nil {
		return err
	}
	moveErr := folders.MoveToTrash(installation)
	if startedMeanwhile := manager.requireUnused(installation); startedMeanwhile != nil {
		return errors.Join(startedMeanwhile, manager.undoMoveToTrash(ctx, folders, installation, moveErr == nil))
	}
	if moveErr == nil {
		moveErr = folders.EmptyTrash(installation.ID)
	}
	if moveErr != nil {
		return errors.Join(ErrFilesHeld, moveErr)
	}
	return manager.recordDeletion(ctx, installation, event)
}

func (manager *Manager) undoMoveToTrash(ctx context.Context, folders *backendinventory.Folders, installation backendinventory.Installation, moved bool) error {
	continuesAnEarlierDeletion := installation.FileState == backendinventory.FilesDeleting
	if continuesAnEarlierDeletion {
		return nil
	}
	if moved {
		if err := folders.RestoreFromTrash(installation); err != nil {
			return err
		}
	}
	return manager.setFileState(ctx, installation, installation.FileState)
}

func (manager *Manager) setFileState(ctx context.Context, installation backendinventory.Installation, state backendinventory.FileState) error {
	return manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return records.SetFileState(ctx, installation.ID, state)
	})
}

func (manager *Manager) recordDeletion(ctx context.Context, installation backendinventory.Installation, event recordedEvent) error {
	return manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return errors.Join(records.SetFileState(ctx, installation.ID, backendinventory.FilesDeleted), event.succeed(ctx, records))
	})
}
