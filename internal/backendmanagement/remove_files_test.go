package backendmanagement

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
)

func TestDeletingAnOldInstallationKeepsItsHistory(t *testing.T) {
	node := newEnabledNode(t)
	old, active := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, old)
	node.activate(t, active)
	eventsBefore := len(node.events(t))
	if err := node.tryDelete(t, old); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(node.folderOf(old)); !os.IsNotExist(err) {
		t.Fatalf("the folder still exists: %v", err)
	}
	record := node.installation(t, old.ID)
	if record.FileState != backendinventory.FilesDeleted || record.TreeSHA256 != old.TreeSHA256 || record.Version != "b1" || record.Payloads[0] != old.Payloads[0] {
		t.Fatalf("record = %+v", record)
	}
	if events := node.events(t); len(events) != eventsBefore+1 {
		t.Fatalf("events = %d, want %d", len(events), eventsBefore+1)
	}
	node.expectNewestEvent(t, backendinventory.ActionDeleteFiles, backendinventory.ResultSucceeded)
	if err := node.tryActivate(t, old); !errors.Is(err, ErrFilesDeleted) {
		t.Fatalf("activation of deleted files = %v", err)
	}
	if err := node.tryDelete(t, old); !errors.Is(err, ErrFilesDeleted) {
		t.Fatalf("second deletion = %v", err)
	}
	node.expectActive(t, active)
}

func TestFilesInUseAreNotDeleted(t *testing.T) {
	node := newNodeWithConfiguredLlama(t)
	node.enable(t)
	existing := node.onlyInstallation(t)
	idle, active := node.install(t, "b1"), node.install(t, "b2")
	node.activate(t, active)
	node.runtimes.setRunning(backendkind.LlamaServer, node.manager.launchable(active), node.manager.launchable(idle))
	for name, refusal := range map[string]struct {
		installation backendinventory.Installation
		want         error
	}{
		"active":             {active, ErrInstallationActive},
		"separate runtime":   {idle, ErrInstallationInUse},
		"on disk before":     {existing, ErrNotManaged},
		"unknown":            {backendinventory.Installation{ID: "ffffffff", BackendID: backendkind.LlamaServer}, backendinventory.ErrUnknownInstallation},
		"of another backend": {backendinventory.Installation{ID: idle.ID, BackendID: backendkind.SDServer}, backendinventory.ErrUnknownInstallation},
	} {
		if err := node.tryDelete(t, refusal.installation); !errors.Is(err, refusal.want) {
			t.Errorf("%s: got %v, want %v", name, err, refusal.want)
		}
	}
	for _, installation := range []backendinventory.Installation{active, idle, existing} {
		node.expectState(t, installation, backendinventory.FilesReady)
		if _, err := os.Stat(node.manager.directory.ExecutablePath(installation)); err != nil {
			t.Errorf("%s lost its files: %v", installation.ID, err)
		}
	}
}

func TestABackendThatStartsDuringTheDeletionKeepsItsFiles(t *testing.T) {
	node := newEnabledNode(t)
	idle := node.install(t, "b1")
	checks := 0
	node.runtimes.beforeList = func() {
		if checks++; checks == 2 {
			node.runtimes.setRunning(backendkind.LlamaServer, node.manager.launchable(idle))
		}
	}
	if err := node.tryDelete(t, idle); !errors.Is(err, ErrInstallationInUse) {
		t.Fatalf("got %v, want the deletion to be undone", err)
	}
	node.expectState(t, idle, backendinventory.FilesReady)
	node.activate(t, idle)
}

func TestAConfiguredPathInsideAManagedFolderIsProtected(t *testing.T) {
	directory := t.TempDir()
	node := newNode(t, directory)
	node.enable(t)
	managed := node.install(t, "b1")
	if _, err := node.manager.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	node.stop(t)
	file := nodeConfig(directory)
	file.Llama.BinaryPath = node.manager.directory.ExecutablePath(managed)
	node = newNodeWithConfig(t, directory, file)
	node.enable(t)
	if err := node.tryDelete(t, managed); !errors.Is(err, ErrInstallationActive) {
		t.Fatalf("got %v, want the active program to be kept", err)
	}
}

func TestALockedFileKeepsTheDeletionOpen(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to delete files in use")
	}
	for name, retry := range map[string]func(*testing.T, *node, backendinventory.Installation) *node{
		"requested again": func(t *testing.T, node *node, installation backendinventory.Installation) *node {
			if err := node.tryDelete(t, installation); err != nil {
				t.Fatal(err)
			}
			return node
		},
		"next start": func(t *testing.T, node *node, _ backendinventory.Installation) *node { return node.restarted(t) },
	} {
		t.Run(name, func(t *testing.T) {
			node := newEnabledNode(t)
			installation := node.install(t, "b1")
			held, err := os.Open(filepath.Join(node.folderOf(installation), installation.Executable))
			if err != nil {
				t.Fatal(err)
			}
			if err := node.tryDelete(t, installation); !errors.Is(err, ErrFilesHeld) {
				_ = held.Close()
				t.Fatalf("got %v, want the files to be held", err)
			}
			node.expectState(t, installation, backendinventory.FilesDeleting)
			node.expectNewestEvent(t, backendinventory.ActionDeleteFiles, backendinventory.ResultFailed)
			if err := node.tryActivate(t, installation); !errors.Is(err, ErrFilesDeleted) {
				t.Errorf("activation of a half deleted backend = %v", err)
			}
			if err := held.Close(); err != nil {
				t.Fatal(err)
			}
			node = retry(t, node, installation)
			node.expectState(t, installation, backendinventory.FilesDeleted)
			node.expectNoFilesLeft(t)
		})
	}
}

func TestDeletionNeedsConnectedRuntimes(t *testing.T) {
	node := newEnabledNode(t)
	installation := node.install(t, "b1")
	node.manager.ConnectRuntimes(nil)
	if err := node.tryDelete(t, installation); !errors.Is(err, ErrStarting) {
		t.Fatalf("got %v although nobody knows what is running", err)
	}
	node.expectState(t, installation, backendinventory.FilesReady)
}
