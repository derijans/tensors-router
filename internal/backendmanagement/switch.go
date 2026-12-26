package backendmanagement

import (
	"context"
	"database/sql"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendsettings"
)

func (manager *Manager) Enable(ctx context.Context) (backendsettings.Outcome, error) {
	release, err := manager.operations.reserveAll()
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	defer release()
	if manager.settings.Decision().Locked() {
		return backendsettings.Outcome{}, backendsettings.ErrLocked
	}
	existing, err := manager.findExistingBinaries(ctx)
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	manager.cleanUpInterrupted(ctx)
	var sourcesNotImported []string
	outcome, err := manager.settings.Enable(ctx, func(ctx context.Context, transaction *sql.Tx) error {
		records := backendinventory.RecordsIn(transaction)
		if sourcesNotImported, err = importSourcesOnce(ctx, records, manager.updates); err != nil {
			return err
		}
		return recordExistingBinaries(ctx, records, existing)
	})
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	outcome.NotImported = append(outcome.NotImported, sourcesNotImported...)
	if unavailable := manager.selectActiveInstallations(ctx); unavailable != nil {
		manager.logger.Printf("managed backends are not available reason=%v", unavailable)
	}
	return outcome, nil
}

func (manager *Manager) Disable(ctx context.Context) (backendsettings.Outcome, error) {
	release, err := manager.operations.reserveAll()
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	defer release()
	outcome, err := manager.settings.Disable(ctx)
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	for _, binary := range manager.configured {
		binary.selectIn(manager.selections[binary.kind.ID])
	}
	return outcome, nil
}
