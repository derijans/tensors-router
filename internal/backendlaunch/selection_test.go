package backendlaunch_test

import (
	"context"
	"errors"
	"testing"

	"tensors-router/internal/backendlaunch"
)

func TestAFailedReplacementRestoresTheReasonWhyNothingMayStart(t *testing.T) {
	filesChanged := errors.New("files changed")
	selection := backendlaunch.NewSelection("llama.cpp")
	selection.Select(backendlaunch.Installation{ID: "b1"})
	selection.Withhold(filesChanged)
	if _, err := selection.Current(); !errors.Is(err, filesChanged) {
		t.Fatalf("a withheld backend may start: %v", err)
	}
	change := backendlaunch.SwitchInstallation(selection, backendlaunch.Installation{ID: "b2"}, func(context.Context) error { return nil })
	change.Apply()
	if installation, err := selection.Current(); err != nil || installation.ID != "b2" {
		t.Fatalf("selected = %+v, %v", installation, err)
	}
	if err := change.Revert(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := selection.Current(); !errors.Is(err, filesChanged) {
		t.Fatalf("after going back: %v", err)
	}
}
