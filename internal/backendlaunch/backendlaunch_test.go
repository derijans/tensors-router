package backendlaunch_test

import (
	"context"
	"errors"
	"testing"

	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/native"
)

func TestFailedFirstInstallationLeavesNothingInstalled(t *testing.T) {
	selection := backendlaunch.NewSelection("llama.cpp")
	startFailure := errors.New("missing library")
	change := backendlaunch.SwitchInstallation(selection, backendlaunch.Installation{ID: "b1", BinaryPath: "llama-server"}, func(context.Context) error {
		t.Error("an installation that did not start was saved")
		return nil
	})

	err := backendlaunch.Replace(t.Context(), change, backendlaunch.ProcessSwitch{
		ToCurrentProfile:  func(context.Context) error { return startFailure },
		ToPreviousProfile: func(context.Context) error { return nil },
	})

	if !errors.Is(err, startFailure) {
		t.Fatalf("replacement returned %v, want the start failure", err)
	}
	var notInstalled *backendlaunch.NotInstalledError
	if _, err := selection.Current(); !errors.As(err, &notInstalled) || err.Error() != "no llama.cpp backend is installed on this node" {
		t.Fatalf("selection returned %v after the rollback", err)
	}
}

func TestExitOfAnEarlierProcessDoesNotEndTheLaunchThatFollowedIt(t *testing.T) {
	var record backendlaunch.Record[native.LaunchProfile]
	earlierProcessExited := record.Begin(native.LaunchProfile{InstallationID: "old"})
	laterProcessExited := record.Begin(native.LaunchProfile{InstallationID: "new"})

	earlierProcessExited()
	if running, ok := record.Running(); !ok || running.Installation.ID != "new" {
		t.Fatalf("running = %v, %t after the earlier process exited", running, ok)
	}
	laterProcessExited()
	if running, ok := record.Running(); ok {
		t.Fatalf("running = %v although its process exited", running)
	}
}
