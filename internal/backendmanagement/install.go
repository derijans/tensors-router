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
			if err != nil || !request.Activate {
				return err
			}
			return manager.activate(ctx, operation, installed)
		},
	})
}

func (manager *Manager) install(ctx context.Context, operation *Operation, installation backendinventory.Installation, payloads []Payload) (backendinventory.Installation, error) {
	err := manager.recordEvent(ctx, subjectOf(installation, backendinventory.ActionInstall), func(event recordedEvent) error {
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
		if err := manager.fillStaging(ctx, operation, staging, payloads, &installation); err != nil {
			return err
		}
		operation.enter(StepFinishing)
		installation.Folder = backendinventory.InstallationFolder(installation.BackendID, installation.Provenance, installation.ID)
		if err := staging.MoveInto(ctx, installation.Folder); err != nil {
			return err
		}
		operation.enter(StepRecording)
		err = manager.inventory.Change(ctx, func(records backendinventory.Records) error {
			return errors.Join(records.AddInstallation(ctx, installation), event.succeed(ctx, records))
		})
		if err != nil {
			return errors.Join(err, folders.RemoveUnfinishedInstallation(installation.BackendID, installation.ID))
		}
		installation.FileState = backendinventory.FilesReady
		return nil
	})
	return installation, err
}

func (manager *Manager) discardStaging(operation *Operation, staging *backendinventory.Staging) {
	operation.enter(StepCleaningUp)
	manager.logCleanUp("staging", staging.Discard())
}

func (manager *Manager) fillStaging(ctx context.Context, operation *Operation, staging *backendinventory.Staging, payloads []Payload, installation *backendinventory.Installation) error {
	operation.enter(StepReceiving)
	received, err := manager.receiveAll(ctx, operation, staging, payloads)
	if err != nil {
		return err
	}
	operation.recordReceived(received)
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
