package backendinventory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

var ErrUnknownInstallation = errors.New("this backend installation is not in the history")

const installationColumns = `id, backend_id, version, build, origin, trust, source_url, release_id, release_published_at,
	payloads, tree_sha256, size_bytes, folder, executable, file_state, file_state_changed_at, installed_at`

func (records Records) AddInstallation(ctx context.Context, installation Installation) error {
	payloads, err := json.Marshal(append([]Payload{}, installation.Payloads...))
	if err != nil {
		return err
	}
	now := currentTime()
	_, err = records.database.ExecContext(ctx, `INSERT INTO backend_installations (`+installationColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		installation.ID, installation.BackendID, installation.Version, installation.Build, installation.Origin, installation.Trust,
		installation.SourceURL, installation.ReleaseID, storedTime(installation.ReleasePublishedAt), string(payloads), installation.TreeSHA256,
		installation.SizeBytes, installation.Folder, installation.Executable, FilesReady, now, now)
	return err
}

func (records Records) Installation(ctx context.Context, id string) (Installation, error) {
	installation, err := scanInstallation(records.database.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM backend_installations WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Installation{}, ErrUnknownInstallation
	}
	return installation, err
}

func (records Records) Installations(ctx context.Context) ([]Installation, error) {
	rows, err := records.database.QueryContext(ctx, `SELECT `+installationColumns+` FROM backend_installations ORDER BY installed_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	installations := []Installation{}
	for rows.Next() {
		installation, err := scanInstallation(rows)
		if err != nil {
			return nil, err
		}
		installations = append(installations, installation)
	}
	return installations, rows.Err()
}

func (records Records) SetFileState(ctx context.Context, id string, state FileState) error {
	result, err := records.database.ExecContext(ctx, `UPDATE backend_installations SET file_state = ?, file_state_changed_at = ?
		WHERE id = ? AND file_state <> ?`, state, currentTime(), id, FilesDeleted)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return fmt.Errorf("the file state of installation %s cannot become %s: %w", id, state, ErrUnknownInstallation)
	}
	return nil
}

func (records Records) RecordReceivedAgain(ctx context.Context, id string, payloads []Payload, trust Trust) error {
	encoded, err := json.Marshal(payloads)
	if err != nil {
		return err
	}
	_, err = records.database.ExecContext(ctx, `UPDATE backend_installations SET payloads = ?, trust = ? WHERE id = ?`, string(encoded), trust, id)
	return err
}

type rowScanner interface {
	Scan(destinations ...any) error
}

func scanInstallation(row rowScanner) (Installation, error) {
	var installation Installation
	var payloads string
	var publishedAt, stateChangedAt, installedAt int64
	if err := row.Scan(&installation.ID, &installation.BackendID, &installation.Version, &installation.Build, &installation.Origin, &installation.Trust,
		&installation.SourceURL, &installation.ReleaseID, &publishedAt, &payloads, &installation.TreeSHA256, &installation.SizeBytes,
		&installation.Folder, &installation.Executable, &installation.FileState, &stateChangedAt, &installedAt); err != nil {
		return Installation{}, err
	}
	if err := json.Unmarshal([]byte(payloads), &installation.Payloads); err != nil {
		return Installation{}, fmt.Errorf("read the stored payloads of installation %s: %w", installation.ID, err)
	}
	installation.ReleasePublishedAt = loadedTime(publishedAt)
	installation.FileStateChangedAt = loadedTime(stateChangedAt)
	installation.InstalledAt = loadedTime(installedAt)
	return installation, nil
}
