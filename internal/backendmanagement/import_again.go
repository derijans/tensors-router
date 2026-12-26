package backendmanagement

import (
	"context"
	"database/sql"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
)

func (manager *Manager) ImportAgain(ctx context.Context, file config.Config) (backendsettings.Outcome, error) {
	release, err := manager.operations.reserveAll()
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	defer release()
	var sourcesNotImported []string
	outcome, err := manager.settings.ImportAgain(ctx, file, func(ctx context.Context, transaction *sql.Tx) error {
		sourcesNotImported, err = importSources(ctx, backendinventory.RecordsIn(transaction), file.Updates)
		return err
	})
	if err != nil {
		return backendsettings.Outcome{}, err
	}
	outcome.NotImported = append(outcome.NotImported, sourcesNotImported...)
	return outcome, nil
}
