package backendmanagement

import (
	"context"
	"errors"
	"io/fs"

	"tensors-router/internal/backendinventory"
)

func (manager *Manager) cleanUpInterrupted(ctx context.Context) {
	folders, err := manager.directory.Open()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		manager.logCleanUp("open", err)
		return
	}
	if folders != nil {
		defer folders.Close()
		manager.logCleanUp("staging", folders.ClearStaging())
	}
	manager.logCleanUp("interrupted operations", manager.failInterruptedOperations(ctx, folders))
	history, err := manager.inventory.Read().Installations(ctx)
	if err != nil {
		manager.logCleanUp("history", err)
		return
	}
	for _, installation := range history {
		manager.logCleanUp(installation.ID, manager.settleFiles(ctx, folders, installation))
	}
	manager.logCleanUp("trash", emptyWholeTrash(folders))
}

func (manager *Manager) logCleanUp(subject string, err error) {
	if err != nil {
		manager.logger.Printf("backend clean-up is incomplete subject=%q error=%v", subject, err)
	}
}

func (manager *Manager) failInterruptedOperations(ctx context.Context, folders *backendinventory.Folders) error {
	interrupted, err := manager.inventory.Read().RunningEvents(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, event := range interrupted {
		failures = append(failures, manager.failInterruptedOperation(ctx, folders, event))
	}
	return errors.Join(failures...)
}

func (manager *Manager) failInterruptedOperation(ctx context.Context, folders *backendinventory.Folders, event backendinventory.Event) error {
	if event.Action == backendinventory.ActionInstall && folders != nil {
		_, err := manager.inventory.Read().Installation(ctx, event.InstallationID)
		if errors.Is(err, backendinventory.ErrUnknownInstallation) {
			err = folders.RemoveUnfinishedInstallation(event.BackendID, event.InstallationID)
		}
		if err != nil {
			return err
		}
	}
	return manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return records.FinishEvent(ctx, event.ID, backendinventory.ResultFailed, errInterrupted.Error())
	})
}

func (manager *Manager) settleFiles(ctx context.Context, folders *backendinventory.Folders, installation backendinventory.Installation) error {
	switch {
	case !installation.Managed():
		return nil
	case installation.FileState == backendinventory.FilesDeleting:
		return manager.finishInterruptedDeletion(ctx, folders, installation)
	case installation.FileState != backendinventory.FilesReady && installation.FileState != backendinventory.FilesChanged:
		return nil
	}
	exist, err := manager.directory.FilesExist(installation)
	if err != nil || exist {
		return err
	}
	return manager.storeObservedState(ctx, installation, backendinventory.FilesMissing)
}

func (manager *Manager) finishInterruptedDeletion(ctx context.Context, folders *backendinventory.Folders, installation backendinventory.Installation) error {
	return manager.recordEvent(ctx, subjectOf(installation, backendinventory.ActionDeleteFiles), func(event recordedEvent) error {
		if folders != nil {
			if err := errors.Join(folders.MoveToTrash(installation), folders.EmptyTrash(installation.ID)); err != nil {
				return errors.Join(ErrFilesHeld, err)
			}
		}
		return manager.recordDeletion(ctx, installation, event)
	})
}

func emptyWholeTrash(folders *backendinventory.Folders) error {
	if folders == nil {
		return nil
	}
	trashed, err := folders.TrashedInstallations()
	if err != nil {
		return err
	}
	var failures []error
	for _, installationID := range trashed {
		failures = append(failures, folders.EmptyTrash(installationID))
	}
	return errors.Join(failures...)
}
