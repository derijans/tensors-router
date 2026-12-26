package backendmanagement

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
)

func TestSwitchingForwardAndBack(t *testing.T) {
	node := newEnabledNode(t)
	first, second := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, first)
	node.activate(t, second)
	node.expectActive(t, second)
	node.activate(t, first)
	node.expectActive(t, first)
	active, _, err := node.inventory.Read().Active(t.Context(), backendkind.LlamaServer)
	if err != nil || active.PreviousInstallationID != second.ID {
		t.Fatalf("previous = %+v (%v), want %s", active, err, second.ID)
	}
	node.restarted(t).expectActive(t, first)
}

func changeOneByte(t *testing.T, path string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content[len(content)-1] ^= 1
	if err := os.WriteFile(path, content, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestAChangedByteStopsActivationAndStart(t *testing.T) {
	node := newEnabledNode(t)
	active, idle := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, active)
	program := filepath.Join(node.folderOf(active), active.Executable)
	changeOneByte(t, program)
	changeOneByte(t, filepath.Join(node.folderOf(idle), idle.Executable))

	var unusable *UnusableFilesError
	if err := node.tryActivate(t, idle); !errors.As(err, &unusable) || unusable.State != backendinventory.FilesChanged {
		t.Fatalf("activation of changed files = %v", err)
	}
	node.expectState(t, idle, backendinventory.FilesChanged)
	node.expectActive(t, active)

	node = node.restarted(t)
	node.expectState(t, active, backendinventory.FilesChanged)
	if _, err := node.manager.Selections()[backendkind.LlamaServer].Current(); !errors.As(err, &unusable) {
		t.Fatalf("a changed backend can be started: %v", err)
	}

	changeOneByte(t, program)
	node.activate(t, active)
	node.expectActive(t, active)
	node.expectState(t, active, backendinventory.FilesReady)
}

func TestMissingFilesAreNoticedAtTheStart(t *testing.T) {
	node := newEnabledNode(t)
	active, idle := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, active)
	for _, installation := range []backendinventory.Installation{active, idle} {
		if err := os.RemoveAll(node.folderOf(installation)); err != nil {
			t.Fatal(err)
		}
	}
	node = node.restarted(t)
	node.expectState(t, active, backendinventory.FilesMissing)
	node.expectState(t, idle, backendinventory.FilesMissing)
	if _, err := node.manager.Selections()[backendkind.LlamaServer].Current(); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("selection = %v", err)
	}
}

func TestABackendThatDoesNotStartIsNotSaved(t *testing.T) {
	node := newEnabledNode(t)
	first, second := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, first)
	node.runtimes.startError = errors.New("exit status 3")
	var replacement *backendlaunch.ReplacementError
	if err := node.tryActivate(t, second); !errors.As(err, &replacement) {
		t.Fatalf("got %v, want a failed replacement", err)
	}
	node.expectActive(t, first)
	event := node.expectNewestEvent(t, backendinventory.ActionActivate, backendinventory.ResultFailed)
	if event.InstallationID != second.ID || !strings.Contains(event.Detail, "exit status 3") {
		t.Fatalf("event = %+v", event)
	}
}

func (node *node) installWithMarker(t *testing.T, version string, marker string) backendinventory.Installation {
	t.Helper()
	archive := archivetest.Zip(t, archivetest.Entry{Name: "llama-server" + programSuffix(), Content: string(fakeServerProgram(t))}, archivetest.Entry{Name: marker, Content: "marker"})
	return node.installPayload(t, uploadOf(version, contentPayload(version+".zip", archive)))
}

func TestTheTestStartShowsWhyALibraryIsMissing(t *testing.T) {
	node := newEnabledNode(t)
	working := node.install(t, "b1")
	node.activate(t, working)
	broken := node.installWithMarker(t, "b2", "missing-library")
	var failure *TestStartError
	err := node.tryActivate(t, broken)
	if !errors.As(err, &failure) || !strings.Contains(err.Error(), "libggml.so") || !strings.Contains(err.Error(), missingLibraryHint) {
		t.Fatalf("got %v", err)
	}
	node.expectActive(t, working)
}

func TestTheTestStartEndsAProgramThatHangs(t *testing.T) {
	directory := t.TempDir()
	program := filepath.Join(directory, "server.exe")
	writeProgram(t, program, fakeServerProgram(t))
	if err := os.WriteFile(filepath.Join(directory, "hangs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := testStartWithin(t.Context(), 3*time.Second, program, "--version")
	if !errors.Is(err, errTestStartTimedOut) || !strings.Contains(err.Error(), "waiting forever") {
		t.Fatalf("got %v, want a time-out with the output", err)
	}
	cancelled, cancel := context.WithCancelCause(t.Context())
	cancel(ErrCancelled)
	if err := testStartWithin(cancelled, time.Minute, program, "--version"); !errors.Is(err, ErrCancelled) {
		t.Fatalf("got %v, want the cancellation", err)
	}
	if err := os.Remove(program); err != nil {
		t.Fatalf("the ended program still runs: %v", err)
	}
}

func TestKoboldIsNotTestStarted(t *testing.T) {
	node := newEnabledNode(t)
	request := uploadOf("v1", contentPayload("koboldcpp.exe", fakeServerProgram(t)))
	request.BackendID = backendkind.KoboldCPP
	installation := node.installPayload(t, request)
	program := node.manager.directory.ExecutablePath(installation)
	if err := testStart(t.Context(), backendkind.KoboldCPP, program+"-which-does-not-exist"); err != nil {
		t.Fatalf("KoboldCpp was started for a test: %v", err)
	}
	node.activate(t, installation)
	node.expectActive(t, installation)
}

func TestWaitingForRunningRequestsCanBeCancelled(t *testing.T) {
	node := newEnabledNode(t)
	first, second := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, first)
	node.runtimes.untilIdle, node.runtimes.waiting = make(chan struct{}), make(chan struct{})
	operation, err := node.manager.Activate(t.Context(), second.BackendID, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	<-node.runtimes.waiting
	if progress := operation.Progress(); progress.Step != StepWaitingForIdle || !progress.Cancellable {
		t.Fatalf("progress = %+v", progress)
	}
	if err := node.manager.CancelOperation(second.BackendID); err != nil {
		t.Fatal(err)
	}
	if err := node.finish(t, operation, nil); !errors.Is(err, ErrCancelled) {
		t.Fatalf("got %v", err)
	}
	node.expectActive(t, first)
	node.expectNewestEvent(t, backendinventory.ActionActivate, backendinventory.ResultCancelled)
}

func TestAReplacementThatBeganCannotBeCancelled(t *testing.T) {
	node := newEnabledNode(t)
	installation := node.install(t, "b1")
	cancelled := make(chan error, 1)
	node.manager.operations.enterStep = func(step Step) {
		if step == StepReplacing {
			cancelled <- node.manager.CancelOperation(installation.BackendID)
		}
	}
	node.activate(t, installation)
	if err := <-cancelled; !errors.Is(err, ErrNotCancellable) {
		t.Fatalf("cancelling a begun replacement = %v", err)
	}
	node.expectActive(t, installation)
}
