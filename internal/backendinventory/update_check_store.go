package backendinventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type FoundRelease struct {
	ReleaseID   string    `json:"release_id"`
	Version     string    `json:"version"`
	PublishedAt time.Time `json:"published_at"`
	Build       string    `json:"build"`
	Files       []Payload `json:"files"`
	Trust       Trust     `json:"trust"`
	Fallback    bool      `json:"fallback"`
	Rolling     bool      `json:"rolling,omitempty"`
	NeedsChoice bool      `json:"needs_choice"`
	Reason      string    `json:"reason"`
}

type UpdateCheck struct {
	BackendID   string
	CheckedAt   time.Time
	SucceededAt time.Time
	RetryAt     time.Time
	Error       string
	Found       *FoundRelease
}

func (records Records) UpdateCheck(ctx context.Context, backendID string) (UpdateCheck, error) {
	check := UpdateCheck{BackendID: backendID}
	var checkedAt, succeededAt, retryAt int64
	var found string
	err := records.database.QueryRowContext(ctx, `SELECT checked_at, succeeded_at, retry_at, error, found FROM backend_update_checks WHERE backend_id = ?`, backendID).
		Scan(&checkedAt, &succeededAt, &retryAt, &check.Error, &found)
	if errors.Is(err, sql.ErrNoRows) {
		return check, nil
	}
	if err != nil {
		return UpdateCheck{}, err
	}
	if err := json.Unmarshal([]byte(found), &check.Found); err != nil {
		return UpdateCheck{}, fmt.Errorf("read the stored update check of %s: %w", backendID, err)
	}
	check.CheckedAt, check.SucceededAt, check.RetryAt = loadedTime(checkedAt), loadedTime(succeededAt), loadedTime(retryAt)
	return check, nil
}

func (records Records) PutUpdateCheck(ctx context.Context, check UpdateCheck) error {
	found, err := json.Marshal(check.Found)
	if err != nil {
		return err
	}
	_, err = records.database.ExecContext(ctx, `INSERT INTO backend_update_checks (backend_id, checked_at, succeeded_at, retry_at, error, found)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(backend_id) DO UPDATE SET
			checked_at = excluded.checked_at, succeeded_at = excluded.succeeded_at, retry_at = excluded.retry_at,
			error = excluded.error, found = excluded.found`,
		check.BackendID, storedTime(check.CheckedAt), storedTime(check.SucceededAt), storedTime(check.RetryAt), multipleLines(check.Error, maximumDetailLength), string(found))
	return err
}

func (records Records) ForgetUpdateCheck(ctx context.Context, backendID string) error {
	_, err := records.database.ExecContext(ctx, `DELETE FROM backend_update_checks WHERE backend_id = ?`, backendID)
	return err
}
