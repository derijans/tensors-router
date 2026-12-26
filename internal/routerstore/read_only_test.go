package routerstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenReadOnlyReadsButNeverWrites(t *testing.T) {
	ctx := context.Background()
	directory := filepath.Join(t.TempDir(), "with space#and%hash")
	path := filepath.Join(directory, "analytics.sqlite")
	handle, err := Open(ctx, Config{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	database, err := OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var modules int
	if err := database.QueryRow(`SELECT COUNT(*) FROM routerstore_schema_versions`).Scan(&modules); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`CREATE TABLE unwanted (id INTEGER)`); err == nil {
		t.Fatal("wrote through a read-only handle")
	}
}

func TestOpenReadOnlyDoesNotCreateAMissingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "analytics.sqlite")
	if _, err := OpenReadOnly(context.Background(), path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open error = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("missing database was created: %v", err)
	}
}
