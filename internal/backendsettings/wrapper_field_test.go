package backendsettings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/config"
)

func writeWrapper(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wrapper.exe")
	if err := os.WriteFile(path, []byte("program"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAWrapperIsSavedOnlyWhenItCanBeStarted(t *testing.T) {
	manager := enabledManager(t, newTestStore(t), fileConfig(t))
	wrapper := writeWrapper(t)
	for name, path := range map[string]string{
		"missing":  filepath.Join(filepath.Dir(wrapper), "missing.exe"),
		"folder":   filepath.Dir(wrapper),
		"relative": "wrapper.exe",
	} {
		_, err := manager.Change(t.Context(), Values{"llama.wrapper_path": path})
		var invalid *InvalidSettingsError
		if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "llama.wrapper_path") || !strings.Contains(err.Error(), filepath.Base(path)) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if _, err := manager.Change(t.Context(), Values{"llama.wrapper_path": " " + wrapper + " "}); err != nil {
		t.Fatal(err)
	}
	if saved := manager.Effective(); saved.Llama.WrapperPath != wrapper || saved.Kobold.WrapperPath != "" {
		t.Fatalf("saved %q for llama.cpp and %q for KoboldCpp", saved.Llama.WrapperPath, saved.Kobold.WrapperPath)
	}
	if restarted := BackendsRestartedFor(Values{"llama.wrapper_path": ""}); len(restarted) != 1 {
		t.Fatalf("a new wrapper restarts %v", restarted)
	}
}

func TestADeletedWrapperDoesNotKeepTheRouterFromStarting(t *testing.T) {
	store, file := newTestStore(t), fileConfig(t)
	manager := enabledManager(t, store, file)
	wrapper := writeWrapper(t)
	if _, err := manager.Change(t.Context(), Values{"sdcpp.wrapper_path": wrapper}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(wrapper); err != nil {
		t.Fatal(err)
	}
	restarted := openManager(t, store, file)
	if restarted.Effective().SDCPP.WrapperPath != wrapper {
		t.Fatalf("wrapper = %q", restarted.Effective().SDCPP.WrapperPath)
	}
	if _, err := restarted.Change(t.Context(), Values{"sdcpp.extra_args": `["--verbose"]`}); err != nil {
		t.Fatalf("another setting cannot be saved any more: %v", err)
	}
}

func TestADatabaseOfVersion0731KeepsWorkingWithoutAWrapper(t *testing.T) {
	store, file := newTestStore(t), fileConfig(t)
	enabledManager(t, store, file)
	if _, err := store.writer.ExecContext(t.Context(), `DELETE FROM backend_settings WHERE key LIKE '%.wrapper_path'`); err != nil {
		t.Fatal(err)
	}
	manager := openManager(t, store, file)
	if effective := manager.Effective(); effective.Kobold.WrapperPath != "" || effective.WhisperCPP.WrapperPath != "" {
		t.Fatalf("effective = %+v", effective.Kobold)
	}
	wrapper := writeWrapper(t)
	change, err := manager.ChangeReversibly(t.Context(), Values{"kobold.wrapper_path": wrapper})
	if err != nil || manager.Effective().Kobold.WrapperPath != wrapper {
		t.Fatalf("wrapper = %q (%v)", manager.Effective().Kobold.WrapperPath, err)
	}
	if err := change.UndoFor(t.Context(), "koboldcpp"); err != nil || manager.Effective().Kobold.WrapperPath != "" {
		t.Fatalf("after the rollback: %q (%v)", manager.Effective().Kobold.WrapperPath, err)
	}
}

func TestTheConfigFileRefusesAWrapperThatCanNeverStart(t *testing.T) {
	file := config.Defaults()
	file.WhisperCPP.WrapperPath = "wrapper.sh"
	if err := file.CheckFileBackends(); err == nil || !strings.Contains(err.Error(), "whispercpp.wrapper_path") {
		t.Fatalf("got %v", err)
	}
}
