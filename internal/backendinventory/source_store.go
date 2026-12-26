package backendinventory

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (records Records) Source(ctx context.Context, backendID string) (Source, error) {
	source := Source{BackendID: backendID}
	var checkSeconds, changedAt int64
	err := records.database.QueryRowContext(ctx, `SELECT kind, repository_url, asset_pattern, include_prereleases, link_url, link_sha256, check_interval_seconds, changed_at
		FROM backend_sources WHERE backend_id = ?`, backendID).
		Scan(&source.Kind, &source.RepositoryURL, &source.AssetPattern, &source.IncludePrereleases, &source.LinkURL, &source.LinkSHA256, &checkSeconds, &changedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return OfficialSource(backendID), nil
	}
	if err != nil {
		return Source{}, err
	}
	source.CheckInterval, source.ChangedAt = time.Duration(checkSeconds)*time.Second, loadedTime(changedAt)
	return source, nil
}

func (records Records) HasSources(ctx context.Context) (bool, error) {
	var stored bool
	err := records.database.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM backend_sources)`).Scan(&stored)
	return stored, err
}

func (records Records) PutSource(ctx context.Context, source Source) error {
	normalized, err := source.Normalized()
	if err != nil {
		return err
	}
	_, err = records.database.ExecContext(ctx, `INSERT INTO backend_sources
		(backend_id, kind, repository_url, asset_pattern, include_prereleases, link_url, link_sha256, check_interval_seconds, changed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(backend_id) DO UPDATE SET
			kind = excluded.kind, repository_url = excluded.repository_url, asset_pattern = excluded.asset_pattern,
			include_prereleases = excluded.include_prereleases, link_url = excluded.link_url, link_sha256 = excluded.link_sha256,
			check_interval_seconds = excluded.check_interval_seconds, changed_at = excluded.changed_at`,
		normalized.BackendID, normalized.Kind, normalized.RepositoryURL, normalized.AssetPattern, normalized.IncludePrereleases,
		normalized.LinkURL, normalized.LinkSHA256, int64(normalized.CheckInterval/time.Second), currentTime())
	return err
}
