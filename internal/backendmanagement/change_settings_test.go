package backendmanagement

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendsettings"
)

var newThreads = SettingsRequest{ApplyNow: true, Values: backendsettings.Values{"llama.extra_args": `["--threads","4"]`}}

func (node *node) threads() string {
	return strings.Join(node.manager.settings.Effective().Llama.ExtraArgs, " ")
}

func (node *node) changeSettings(t *testing.T, request SettingsRequest) error {
	t.Helper()
	result, err := node.manager.ChangeSettings(t.Context(), request)
	if err != nil {
		return err
	}
	for _, operation := range result.Operations {
		err = errors.Join(err, node.finish(t, operation, nil))
	}
	return err
}

func TestSettingsAreAppliedByRestartingOnlyTheirBackend(t *testing.T) {
	node := newEnabledNode(t)
	node.activate(t, node.install(t, "b1"))
	result, err := node.manager.ChangeSettings(t.Context(), SettingsRequest{ApplyNow: true, Values: backendsettings.Values{
		"llama.extra_args": `["--threads","4"]`, "sdcpp.data_dir": "./sd", "backend.mode": "llama_sdcpp",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Operations) != 1 || result.Operations[0].Progress().BackendID != backendkind.LlamaServer {
		t.Fatalf("operations = %+v", result.Operations)
	}
	if err := node.finish(t, result.Operations[0], nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(result.PendingRouterRestart, "sdcpp.data_dir") || node.threads() != "--threads 4" {
		t.Fatalf("pending = %v, threads = %q", result.PendingRouterRestart, node.threads())
	}
	node.expectNewestEvent(t, backendinventory.ActionApplySettings, backendinventory.ResultSucceeded)
}

func TestSettingsThatBreakTheBackendAreTakenBack(t *testing.T) {
	node := newEnabledNode(t)
	node.runtimes.startError = errors.New("unknown argument")
	if err := node.changeSettings(t, newThreads); err == nil || !strings.Contains(err.Error(), "unknown argument") {
		t.Fatalf("err = %v", err)
	}
	if node.threads() != "" {
		t.Fatalf("threads = %q are still saved", node.threads())
	}
	node.expectNewestEvent(t, backendinventory.ActionApplySettings, backendinventory.ResultFailed)
}

func TestSettingsStaySavedWhenTheRestartIsCancelled(t *testing.T) {
	node := newEnabledNode(t)
	node.runtimes.untilIdle, node.runtimes.waiting = make(chan struct{}), make(chan struct{})
	result, err := node.manager.ChangeSettings(t.Context(), newThreads)
	if err != nil {
		t.Fatal(err)
	}
	<-node.runtimes.waiting
	if err := node.manager.CancelOperation(backendkind.LlamaServer); err != nil {
		t.Fatal(err)
	}
	err = node.finish(t, result.Operations[0], nil)
	if !errors.Is(err, ErrCancelled) || !strings.Contains(err.Error(), "apply at the next start") {
		t.Fatalf("err = %v", err)
	}
	if node.threads() != "--threads 4" {
		t.Fatalf("threads = %q", node.threads())
	}
}

func TestSettingsAreNotSavedWhileAnotherOperationBlocksTheRestart(t *testing.T) {
	node := newEnabledNode(t)
	release := make(chan struct{})
	node.runtimes.untilIdle, node.runtimes.waiting = release, make(chan struct{})
	installation := node.install(t, "b1")
	activation, err := node.manager.Activate(t.Context(), installation.BackendID, installation.ID)
	if err != nil {
		t.Fatal(err)
	}
	<-node.runtimes.waiting
	if _, err := node.manager.ChangeSettings(t.Context(), SettingsRequest{ApplyNow: true, Values: backendsettings.Values{
		"kobold.multiuser": "7", "llama.extra_args": `["--threads","4"]`,
	}}); !errors.Is(err, ErrOperationActive) {
		t.Fatalf("err = %v", err)
	}
	if node.threads() != "" {
		t.Fatalf("threads = %q were saved", node.threads())
	}
	close(release)
	if err := node.finish(t, activation, nil); err != nil {
		t.Fatal(err)
	}
	node.runtimes.untilIdle = nil
	if err := node.changeSettings(t, SettingsRequest{ApplyNow: true, Values: backendsettings.Values{"kobold.multiuser": "7"}}); err != nil {
		t.Fatalf("the refused change still blocks KoboldCpp: %v", err)
	}
}

func TestRefusedSettingsBlockNothing(t *testing.T) {
	node := newEnabledNode(t)
	var invalid *backendsettings.InvalidSettingsError
	if err := node.changeSettings(t, SettingsRequest{ApplyNow: true, Values: backendsettings.Values{"llama.extra_args": `["--host","0.0.0.0"]`}}); !errors.As(err, &invalid) {
		t.Fatalf("err = %v", err)
	}
	if err := node.changeSettings(t, newThreads); err != nil {
		t.Fatal(err)
	}
}
