package backendinventory

import (
	"context"
	"database/sql"

	"tensors-router/internal/routerstore"
)

type SchemaModule struct{}

var _ routerstore.Module = SchemaModule{}

func (SchemaModule) Name() string { return "backendinventory" }

func (SchemaModule) Version() int { return 2 }

func (SchemaModule) Migrate(ctx context.Context, db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS backend_installations (
			id TEXT PRIMARY KEY,
			backend_id TEXT NOT NULL,
			version TEXT NOT NULL,
			build TEXT NOT NULL,
			origin TEXT NOT NULL,
			trust TEXT NOT NULL,
			source_url TEXT NOT NULL,
			release_id TEXT NOT NULL,
			release_published_at INTEGER NOT NULL,
			payloads TEXT NOT NULL,
			tree_sha256 TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			folder TEXT NOT NULL,
			executable TEXT NOT NULL,
			file_state TEXT NOT NULL,
			file_state_changed_at INTEGER NOT NULL,
			installed_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS backend_installations_by_backend ON backend_installations (backend_id, installed_at)`,
		`CREATE TABLE IF NOT EXISTS backend_active (
			backend_id TEXT PRIMARY KEY,
			installation_id TEXT NOT NULL REFERENCES backend_installations (id),
			previous_installation_id TEXT REFERENCES backend_installations (id),
			changed_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS backend_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			backend_id TEXT NOT NULL,
			installation_id TEXT NOT NULL,
			action TEXT NOT NULL,
			result TEXT NOT NULL,
			detail TEXT NOT NULL,
			started_at INTEGER NOT NULL,
			finished_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS backend_events_by_backend ON backend_events (backend_id, id)`,
		`CREATE TABLE IF NOT EXISTS backend_sources (
			backend_id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			repository_url TEXT NOT NULL,
			asset_pattern TEXT NOT NULL,
			include_prereleases INTEGER NOT NULL,
			link_url TEXT NOT NULL,
			link_sha256 TEXT NOT NULL,
			check_interval_seconds INTEGER NOT NULL,
			changed_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS backend_update_checks (
			backend_id TEXT PRIMARY KEY,
			checked_at INTEGER NOT NULL,
			succeeded_at INTEGER NOT NULL,
			retry_at INTEGER NOT NULL,
			error TEXT NOT NULL,
			found TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS backend_release_lists (
			repository TEXT PRIMARY KEY,
			etag TEXT NOT NULL,
			fetched_at INTEGER NOT NULL,
			releases TEXT NOT NULL
		)`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (SchemaModule) ImportLegacy(context.Context, *sql.Tx, string) (int64, error) {
	return 0, nil
}
