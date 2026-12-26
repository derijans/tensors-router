package backendinventory

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Active struct {
	BackendID              string
	InstallationID         string
	PreviousInstallationID string
	ChangedAt              time.Time
}

func (records Records) Active(ctx context.Context, backendID string) (Active, bool, error) {
	active := Active{BackendID: backendID}
	var changedAt int64
	err := records.database.QueryRowContext(ctx, `SELECT installation_id, COALESCE(previous_installation_id, ''), changed_at FROM backend_active WHERE backend_id = ?`, backendID).
		Scan(&active.InstallationID, &active.PreviousInstallationID, &changedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Active{}, false, nil
	}
	if err != nil {
		return Active{}, false, err
	}
	active.ChangedAt = loadedTime(changedAt)
	return active, true, nil
}

func (records Records) SetActive(ctx context.Context, backendID string, installationID string) error {
	_, err := records.database.ExecContext(ctx, `INSERT INTO backend_active (backend_id, installation_id, previous_installation_id, changed_at) VALUES (?, ?, NULL, ?)
		ON CONFLICT(backend_id) DO UPDATE SET
			previous_installation_id = installation_id,
			installation_id = excluded.installation_id,
			changed_at = excluded.changed_at
		WHERE installation_id <> excluded.installation_id`, backendID, installationID, currentTime())
	return err
}
