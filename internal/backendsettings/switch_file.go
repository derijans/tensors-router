package backendsettings

import (
	"context"
	"errors"
	"os"

	"tensors-router/internal/routerstore"
)

func ReadSwitchFile(ctx context.Context, databasePath string) (Switch, error) {
	database, err := routerstore.OpenReadOnly(ctx, databasePath)
	if errors.Is(err, os.ErrNotExist) {
		return Switch{}, nil
	}
	if err != nil {
		return Switch{}, err
	}
	defer func() { _ = database.Close() }()
	var tableExists bool
	if err := database.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'backend_management')`).Scan(&tableExists); err != nil {
		return Switch{}, err
	}
	if !tableExists {
		return Switch{}, nil
	}
	return readSwitch(ctx, database)
}
