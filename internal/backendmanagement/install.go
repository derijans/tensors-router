package backendmanagement

import (
	"context"
	"errors"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
)

type InstallRequest struct {
	BackendID  string
	Provenance backendinventory.Provenance
	Payload    Payload
	Companions []Payload
	Activate   bool
}

func (request InstallRequest) payloads() []Payload {
	return append([]Payload{request.Payload}, request.Companions...)
}

func (manager *Manager) Install(request InstallRequest) (*Operation, error) {
	installation := backendinventory.Installation{ID: backendinventory.NewInstallationID(), BackendID: request.BackendID}
	return manager.begin(task{
		subject: subjectOf(installation, backendinventory.ActionInstall),
		mayBegin: func() error {
			if request.Provenance.Origin == backendinventory.OriginExisting {
				return invalidRequest("an existing backend is recorded, not installed")
			}
			provenance, err := request.Provenance.Cleaned()
			if err != nil {
				return &InvalidRequestError{cause: err}
			}
			installation.Provenance = provenance
			if err := request.validatePayloads(); err != nil {
				return err
			}
			if request.Activate {
				_, err = manager.connectedRuntimes()
			}
			return err
		},
		run: func(ctx context.Context, operation *Operation) error {
			installed, err := manager.install(ctx, operation, installation, request.payloads())
			if err != nil || !request.Activate || manager.isSelected(installed) {
				return err
			}
			return manager.activate(ctx, operation, installed)
		},
	})
}

func (manager *Manager) install(ctx context.Context, operation *Operation, wanted backendinventory.Installation, payloads []Payload) (installed backendinventory.Installation, err error) {
	err = manager.recordEvent(ctx, subjectOf(wanted, backendinventory.ActionInstall), func(event recordedEvent) error {
		folders, err := manager.directory.Create()
		if err != nil {
			return err
		}
		defer folders.Close()
		staging, err := folders.Stage(operation.Progress().OperationID)
		if err != nil {
			return err
		}
		defer manager.discardStaging(operation, staging)
		operation.enter(StepReceiving)
		received, err := manager.receiveAll(ctx, operation, staging, payloads)
		if err != nil {
			return err
		}
		operation.recordReceived(received)
		same, exists, err := manager.installedWithSameFile(ctx, wanted, received)
		if err != nil {
			return err
		}
		if exists {
			installed, err = manager.keepInstalled(ctx, operation, same, wanted, received, event)
			return err
		}
		installed, err = manager.addInstallation(ctx, operation, folders, staging, received, wanted, event)
		return err
	})
	return installed, err
}

func (manager *Manager) addInstallation(ctx context.Context, operation *Operation, folders *backendinventory.Folders, staging *backendinventory.Staging, received []backendinventory.Payload, installation backendinventory.Installation, event recordedEvent) (backendinventory.Installation, error) {
	if installation.Origin == backendinventory.OriginLink {
		installation.Version = linkedVersion(received[programPayload])
	}
	if err := manager.fillStaging(ctx, operation, staging, received, &installation); err != nil {
		return backendinventory.Installation{}, err
	}
	operation.enter(StepFinishing)
	installation.Folder = backendinventory.InstallationFolder(installation.BackendID, installation.Provenance, installation.ID)
	if err := staging.MoveInto(ctx, installation.Folder); err != nil {
		return backendinventory.Installation{}, err
	}
	operation.enter(StepRecording)
	err := manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		return errors.Join(records.AddInstallation(ctx, installation), event.succeed(ctx, records))
	})
	if err != nil {
		return backendinventory.Installation{}, errors.Join(err, folders.RemoveUnfinishedInstallation(installation.BackendID, installation.ID))
	}
	installation.FileState = backendinventory.FilesReady
	return installation, nil
}

func (manager *Manager) discardStaging(operation *Operation, staging *backendinventory.Staging) {
	operation.enter(StepCleaningUp)
	manager.logCleanUp("staging", staging.Discard())
}

func (manager *Manager) fillStaging(ctx context.Context, operation *Operation, staging *backendinventory.Staging, received []backendinventory.Payload, installation *backendinventory.Installation) error {
	kind, _ := backendkind.Lookup(installation.BackendID)
	operation.enter(StepUnpacking)
	executable, err := manager.unpackAll(ctx, staging, received, kind)
	if err != nil {
		return err
	}
	tree, err := staging.OpenTree()
	if err != nil {
		return err
	}
	defer tree.Close()
	operation.enter(StepCheckingProgram)
	if err := manager.checkProgram(tree, executable); err != nil {
		return err
	}
	operation.enter(StepHashing)
	digest, err := backendinventory.DigestTree(ctx, tree)
	if err != nil {
		return err
	}
	installation.Payloads = received
	installation.Executable = executable
	installation.TreeSHA256, installation.SizeBytes = digest.SHA256, digest.SizeBytes
	return nil
}
