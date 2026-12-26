package backendsettings

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/config"
	"tensors-router/internal/memorysamples"
	"tensors-router/internal/routerstore/routerstoretest"
)

func TestOpenNamesTheSettingThatCollidesWithTheConfigFile(t *testing.T) {
	store := newTestStore(t)
	file := fileConfig(t)
	enabledManager(t, store, file)
	file.Server.Bind = "127.0.0.1:5003"
	_, err := Open(context.Background(), store, file)
	if err == nil {
		t.Fatal("started with colliding addresses")
	}
	for _, want := range []string{"server.bind", "whispercpp.backend_url", "force_disable_backend_management"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
}

func TestDatabaseModeIgnoresBrokenBackendSectionsOfTheConfigFile(t *testing.T) {
	store := newTestStore(t)
	file := fileConfig(t)
	enabledManager(t, store, file)
	file.Backend.Mode = "broken"
	file.Kobold = config.KoboldConfig{BackendURL: "http://0.0.0.0:1", EmbeddingsBackendURL: "broken", ExtraArgs: []string{"--host"}}
	file.Updates.Enabled = true
	file.Updates.CheckInterval = 0
	manager := openManager(t, store, file)
	if got := manager.Effective().Kobold.BackendURL; got != config.Defaults().Kobold.BackendURL {
		t.Fatalf("kobold address = %s", got)
	}
	if _, err := manager.Disable(context.Background()); err == nil || !strings.Contains(err.Error(), "backend.mode") {
		t.Fatalf("disabling onto a broken config.yaml = %v", err)
	}
	if !storedState(t, store).Switch.Enabled {
		t.Fatal("switch was turned off although config.yaml cannot be used")
	}
}

func TestImportNamesTheDeprecatedKeysItLeavesOut(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "config.yaml")
	if err := os.WriteFile(path, []byte("kobold:\n  embeddings_backend_url: \"http://127.0.0.1:5004\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	file.Backend.ManagementDir = directory
	outcome, err := openManager(t, newTestStore(t), file).Enable(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"kobold.embeddings_backend_url"}; !slices.Equal(outcome.NotImported, want) {
		t.Fatalf("not imported = %v, want %v", outcome.NotImported, want)
	}
}

func TestDatabaseFromBeforeThisVersionUsesTheConfigFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "analytics.sqlite")
	older := routerstoretest.OpenAt(t, path, memorysamples.SchemaModule{})
	if err := older.Close(); err != nil {
		t.Fatal(err)
	}
	management, err := ReadSwitchFile(ctx, path)
	if err != nil || management != (Switch{}) {
		t.Fatalf("switch of an older database = %+v, %v", management, err)
	}
	upgraded := routerstoretest.OpenAt(t, path, memorysamples.SchemaModule{}, SchemaModule{})
	manager := openManager(t, NewStore(upgraded.DB(), upgraded.Reader()), fileConfig(t))
	if decision := manager.Decision(); decision.Reason != ReasonNeverEnabled {
		t.Fatalf("decision = %+v", decision)
	}
	if _, err := manager.Enable(ctx); err != nil {
		t.Fatal(err)
	}
	if management, err = ReadSwitchFile(ctx, path); err != nil || !management.Enabled {
		t.Fatalf("switch read beside a running router = %+v, %v", management, err)
	}
}

func TestReadSwitchFileTreatsAMissingDatabaseAsOff(t *testing.T) {
	management, err := ReadSwitchFile(context.Background(), filepath.Join(t.TempDir(), "missing.sqlite"))
	if err != nil || management != (Switch{}) {
		t.Fatalf("switch = %+v, %v", management, err)
	}
}
