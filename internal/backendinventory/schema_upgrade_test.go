package backendinventory

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/routerstore/routerstoretest"
)

type firstSchemaVersion struct{ SchemaModule }

func (firstSchemaVersion) Version() int { return 1 }

func (firstSchemaVersion) Migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE backend_installations (
			id TEXT PRIMARY KEY, backend_id TEXT NOT NULL, version TEXT NOT NULL, build TEXT NOT NULL, origin TEXT NOT NULL,
			trust TEXT NOT NULL, source_url TEXT NOT NULL, release_id TEXT NOT NULL, release_published_at INTEGER NOT NULL,
			payloads TEXT NOT NULL, tree_sha256 TEXT NOT NULL, size_bytes INTEGER NOT NULL, folder TEXT NOT NULL,
			executable TEXT NOT NULL, file_state TEXT NOT NULL, file_state_changed_at INTEGER NOT NULL, installed_at INTEGER NOT NULL
		);
		CREATE INDEX backend_installations_by_backend ON backend_installations (backend_id, installed_at);
		CREATE TABLE backend_active (
			backend_id TEXT PRIMARY KEY, installation_id TEXT NOT NULL REFERENCES backend_installations (id),
			previous_installation_id TEXT REFERENCES backend_installations (id), changed_at INTEGER NOT NULL
		);
		CREATE TABLE backend_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT, backend_id TEXT NOT NULL, installation_id TEXT NOT NULL, action TEXT NOT NULL,
			result TEXT NOT NULL, detail TEXT NOT NULL, started_at INTEGER NOT NULL, finished_at INTEGER NOT NULL
		);
		CREATE INDEX backend_events_by_backend ON backend_events (backend_id, id);
		INSERT INTO backend_installations VALUES ('0011aabb', 'llama-server', 'b1', 'cpu', 'uploaded', 'uploaded', '', '', 0, '[{"name":"llama.zip","sha256":"aa","size_bytes":5}]', 'cc', 5, 'llama-server/b1-0011aabb', 'llama-server', 'ready', 1000, 1000);
		INSERT INTO backend_active VALUES ('llama-server', '0011aabb', NULL, 1000);
		INSERT INTO backend_events (backend_id, installation_id, action, result, detail, started_at, finished_at) VALUES ('llama-server', '0011aabb', 'install', 'succeeded', '', 1000, 1000);`)
	return err
}

func TestTheFirstSchemaVersionIsUpgradedWithoutLosingTheHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "router.sqlite")
	if err := routerstoretest.OpenAt(t, path, firstSchemaVersion{}).Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		handle := routerstoretest.OpenAt(t, path, SchemaModule{})
		store := NewStore(handle.DB(), handle.Reader())
		installation, err := store.Read().Installation(t.Context(), "0011aabb")
		if err != nil || installation.Version != "b1" || len(installation.Payloads) != 1 {
			t.Fatalf("installation = %+v (%v)", installation, err)
		}
		active, exists, err := store.Read().Active(t.Context(), backendkind.LlamaServer)
		if err != nil || !exists || active.InstallationID != installation.ID {
			t.Fatalf("active = %+v (%v)", active, err)
		}
		events, err := store.Read().Events(t.Context(), EventPage{BackendID: backendkind.LlamaServer, Limit: 10})
		if err != nil || len(events) != 1 {
			t.Fatalf("events = %+v (%v)", events, err)
		}
		change(t, store, func(ctx context.Context, records Records) error {
			return records.PutSource(ctx, OfficialSource(backendkind.LlamaServer))
		})
		if check, err := store.Read().UpdateCheck(t.Context(), backendkind.LlamaServer); err != nil || !check.CheckedAt.IsZero() {
			t.Fatalf("update check = %+v (%v)", check, err)
		}
		if list, err := store.Read().ReleaseList(t.Context(), "https://github.com/owner/name"); err != nil || len(list.Releases) != 0 {
			t.Fatalf("release list = %+v (%v)", list, err)
		}
		if err := handle.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
