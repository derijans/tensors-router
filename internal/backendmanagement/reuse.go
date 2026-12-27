package backendmanagement

import (
	"context"
	"slices"

	"tensors-router/internal/backendinventory"
)

const alreadyInstalledNote = "the received file is the same as an installed one, so nothing was added"

func (manager *Manager) installedWithSameFile(ctx context.Context, wanted backendinventory.Installation, received []backendinventory.Payload) (backendinventory.Installation, bool, error) {
	if wanted.Origin != backendinventory.OriginLink {
		return backendinventory.Installation{}, false, nil
	}
	history, err := manager.inventory.Read().Installations(ctx)
	if err != nil {
		return backendinventory.Installation{}, false, err
	}
	for _, installation := range installationsOf(wanted.BackendID, history) {
		if !installation.Managed() || !installation.HasFiles() || !hasSameFiles(installation.Payloads, received) {
			continue
		}
		if manager.requireUsableFiles(ctx, installation) == nil {
			return installation, true, nil
		}
		if ctx.Err() != nil {
			return backendinventory.Installation{}, false, context.Cause(ctx)
		}
	}
	return backendinventory.Installation{}, false, nil
}

func hasSameFiles(installed []backendinventory.Payload, received []backendinventory.Payload) bool {
	return slices.EqualFunc(installed, received, func(one backendinventory.Payload, other backendinventory.Payload) bool {
		return one.SHA256 == other.SHA256
	})
}

func (manager *Manager) keepInstalled(ctx context.Context, operation *Operation, installed backendinventory.Installation, wanted backendinventory.Installation, received []backendinventory.Payload, event recordedEvent) (backendinventory.Installation, error) {
	installed.Payloads = received
	if installed.Trust == backendinventory.TrustUnchecked {
		installed.Trust = wanted.Trust
	}
	operation.enter(StepRecording)
	err := manager.inventory.Change(ctx, func(records backendinventory.Records) error {
		if err := records.RecordReceivedAgain(ctx, installed.ID, installed.Payloads, installed.Trust); err != nil {
			return err
		}
		return event.succeedWith(ctx, records, alreadyInstalledNote+": "+installed.Name())
	})
	if err != nil {
		return backendinventory.Installation{}, err
	}
	operation.useInstalled(installed.ID, alreadyInstalledNote)
	return installed, nil
}
