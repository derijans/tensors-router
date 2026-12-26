package kobold

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendlaunch"
)

const fakeKoboldAcceptsEverything = "accepts-everything"

type changingLaunchProfiles struct {
	selection *backendlaunch.Selection
	extraArgs []string
}

func (profiles *changingLaunchProfiles) CurrentLaunchProfile() (LaunchProfile, error) {
	installation, err := profiles.selection.Current()
	return LaunchProfile{InstallationID: installation.ID, BinaryPath: installation.BinaryPath, ExtraArgs: profiles.extraArgs, NoModel: true}, err
}

func replaceableFakeKobold(t *testing.T, behavior string) (*Manager, *changingLaunchProfiles, string) {
	t.Helper()
	launchLogPath := filepath.Join(t.TempDir(), "launches.log")
	t.Setenv(fakeKoboldBehaviorEnv, behavior)
	t.Setenv(fakeKoboldLaunchLogEnv, launchLogPath)
	profiles := &changingLaunchProfiles{selection: backendlaunch.NewSelection("KoboldCpp"), extraArgs: []string{"--installed", "old"}}
	profiles.selection.Select(fakeKoboldInstallation("old"))
	manager, err := NewManager(ProcessConfig{BackendURL: "http://" + freeLoopbackAddress(t), ConfigDir: t.TempDir(), DataDir: t.TempDir(), LaunchProfiles: profiles})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Stop(context.Background()) })
	return manager, profiles, launchLogPath
}

func fakeKoboldInstallation(id string) backendlaunch.Installation {
	return backendlaunch.Installation{ID: id, BinaryPath: os.Args[0]}
}

func saveNothing(context.Context) error { return nil }

func TestQueueLimitFlagFollowsTheInstallation(t *testing.T) {
	manager, profiles, launchLogPath := replaceableFakeKobold(t, fakeKoboldPredatesQueueLimit)
	if err := manager.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	t.Setenv(fakeKoboldBehaviorEnv, fakeKoboldAcceptsEverything)
	if err := manager.ReplaceLaunchProfile(t.Context(), backendlaunch.SwitchInstallation(profiles.selection, fakeKoboldInstallation("new"), saveNothing)); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeKoboldBehaviorEnv, fakeKoboldPredatesQueueLimit)
	if err := manager.ReplaceLaunchProfile(t.Context(), backendlaunch.SwitchInstallation(profiles.selection, fakeKoboldInstallation("old"), saveNothing)); err != nil {
		t.Fatal(err)
	}

	var flags []string
	for _, launch := range recordedLaunches(t, launchLogPath) {
		for _, flag := range []string{queueLimitFlag, legacyQueueLimitFlag} {
			if strings.Contains(launch, flag+" 1") {
				flags = append(flags, flag)
			}
		}
	}
	if want := []string{queueLimitFlag, legacyQueueLimitFlag, queueLimitFlag, legacyQueueLimitFlag}; !slices.Equal(flags, want) {
		t.Fatalf("queue limit flags per launch = %v, want %v", flags, want)
	}
}

func TestBackendThatCannotBeSavedIsRolledBackWithTheSettingsItRanWith(t *testing.T) {
	manager, profiles, launchLogPath := replaceableFakeKobold(t, fakeKoboldAcceptsEverything)
	if err := manager.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	profiles.extraArgs = []string{"--saved-but-never-tried"}
	databaseFailure := errors.New("database is read-only")

	err := manager.ReplaceLaunchProfile(t.Context(), backendlaunch.SwitchInstallation(profiles.selection, fakeKoboldInstallation("new"), func(context.Context) error { return databaseFailure }))

	var replacementErr *backendlaunch.ReplacementError
	if !errors.As(err, &replacementErr) || !errors.Is(err, databaseFailure) || replacementErr.RollbackError != nil {
		t.Fatalf("replacement returned %v, want the database failure and a clean rollback", err)
	}
	launches := recordedLaunches(t, launchLogPath)
	if len(launches) != 3 || !strings.Contains(launches[1], "--saved-but-never-tried") || !strings.Contains(launches[2], "--installed old") {
		t.Fatalf("launches = %q, want old, new and the old one with its old settings", launches)
	}
	if running, ok := manager.RunningLaunch(); !ok || running.Installation != fakeKoboldInstallation("old") || !manager.Healthy(t.Context()) {
		t.Fatalf("running = %v, %t after the rollback", running, ok)
	}
}

func TestReplacingAStoppedKoboldDoesNotStartIt(t *testing.T) {
	manager, profiles, launchLogPath := replaceableFakeKobold(t, fakeKoboldAcceptsEverything)

	if err := manager.ReplaceLaunchProfile(t.Context(), backendlaunch.SwitchInstallation(profiles.selection, fakeKoboldInstallation("new"), saveNothing)); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(launchLogPath); !os.IsNotExist(err) {
		t.Fatal("KoboldCpp was started although another backend family may be in use")
	}
}

func TestStartNamesTheMissingInstallation(t *testing.T) {
	manager, err := NewManager(ProcessConfig{BackendURL: "http://127.0.0.1:0", ConfigDir: t.TempDir(), DataDir: t.TempDir(), LaunchProfiles: &changingLaunchProfiles{selection: backendlaunch.NewSelection("KoboldCpp")}})
	if err != nil {
		t.Fatalf("the router must start without an installed backend: %v", err)
	}
	if err := manager.Start(t.Context()); err == nil || err.Error() != "no KoboldCpp backend is installed on this node" {
		t.Fatalf("start returned %v", err)
	}
}

func TestStartRefusesForbiddenArgumentsThatArriveLater(t *testing.T) {
	manager, profiles, launchLogPath := replaceableFakeKobold(t, fakeKoboldAcceptsEverything)
	profiles.extraArgs = []string{"--host=0.0.0.0"}

	if err := manager.Start(t.Context()); err == nil || !strings.Contains(err.Error(), "--host") {
		t.Fatalf("start returned %v, want the refused argument", err)
	}
	if _, err := os.Stat(launchLogPath); !os.IsNotExist(err) {
		t.Fatal("a backend was started with an address that opens it to the network")
	}
}
