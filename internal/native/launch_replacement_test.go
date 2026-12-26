package native

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendlaunch"
)

type profilePerRead struct {
	profiles []LaunchProfile
	reads    int
}

func (source *profilePerRead) CurrentLaunchProfile() (LaunchProfile, error) {
	profile := source.profiles[source.reads%len(source.profiles)]
	source.reads++
	return profile, nil
}

func fakeLaunchProfiles(t *testing.T, versions ...string) []LaunchProfile {
	t.Helper()
	binary, err := os.ReadFile(buildFakeNativeServer(t))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profiles := make([]LaunchProfile, 0, len(versions))
	for _, version := range versions {
		binaryPath := filepath.Join(root, version, "server.exe")
		if err := os.Mkdir(filepath.Dir(binaryPath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(binaryPath, binary, 0o700); err != nil {
			t.Fatal(err)
		}
		profiles = append(profiles, LaunchProfile{InstallationID: version, BinaryPath: binaryPath, ExtraArgs: []string{"--from-" + version}})
	}
	return profiles
}

func llamaManagerWith(t *testing.T, source LaunchProfileSource) *Manager {
	t.Helper()
	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, "model.kcpps"), []byte(`{"model":"C:/models/model.gguf"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	manager, err := NewLlamaManager(ProcessConfig{BackendURL: "http://127.0.0.1:0", ConfigDir: configDir, DataDir: t.TempDir(), LaunchProfiles: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Unload(context.Background()) })
	return manager
}

func TestOneStartNeverMixesTwoInstallations(t *testing.T) {
	manager := llamaManagerWith(t, &profilePerRead{profiles: fakeLaunchProfiles(t, "first", "second")})

	for range 2 {
		if err := manager.ReloadConfig(t.Context(), "model.kcpps"); err != nil {
			t.Fatal(err)
		}
		running, ok := manager.RunningLaunch()
		if !ok {
			t.Fatal("no installation is recorded for the running process")
		}
		directory := filepath.Dir(manager.cmd.Path)
		libraries, _, _ := strings.Cut(testEnvValue(manager.cmd.Env, nativeLibraryPathEnvName()), string(os.PathListSeparator))
		if running.Installation.BinaryPath != manager.cmd.Path || libraries != directory || !slices.Contains(manager.cmd.Args, "--from-"+running.Installation.ID) {
			t.Fatalf("installation %v started %s with libraries from %q and arguments %v", running.Installation, manager.cmd.Path, libraries, manager.cmd.Args)
		}
		if err := manager.Unload(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, ok := manager.RunningLaunch(); ok {
			t.Fatal("an unloaded backend still reports its installation as running")
		}
	}
}

func TestCrashedProcessNoLongerCountsAsRunning(t *testing.T) {
	manager := llamaManagerWith(t, &profilePerRead{profiles: fakeLaunchProfiles(t, "only")})
	if err := manager.ReloadConfig(t.Context(), "model.kcpps"); err != nil {
		t.Fatal(err)
	}
	if err := manager.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if exitErr := <-manager.exitDone; exitErr == nil {
		t.Fatal("the killed process reported a clean exit")
	}

	if running, ok := manager.RunningLaunch(); ok {
		t.Fatalf("crashed process still counts as running %v", running)
	}
	drift, err := manager.LaunchDrift(t.Context())
	if err != nil || drift != (backendlaunch.Drift{}) {
		t.Fatalf("drift of a crashed process = %v, %v", drift, err)
	}
}
