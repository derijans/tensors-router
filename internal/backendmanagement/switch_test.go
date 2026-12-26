package backendmanagement

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/backendsettings"
)

func newNodeWithConfiguredLlama(t *testing.T) *node {
	t.Helper()
	directory := t.TempDir()
	writeProgram(t, nodeConfig(directory).Llama.BinaryPath+programSuffix(), fakeServerProgram(t))
	return newNode(t, directory)
}

func (node *node) onlyInstallation(t *testing.T) backendinventory.Installation {
	t.Helper()
	history, err := node.inventory.Read().Installations(t.Context())
	if err != nil || len(history) != 1 {
		t.Fatalf("history = %+v (%v), want one installation", history, err)
	}
	return history[0]
}

func TestEnablingRecordsWhatIsOnDiskAndKeepsUsingIt(t *testing.T) {
	node := newNodeWithConfiguredLlama(t)
	selection := node.manager.Selections()[backendkind.LlamaServer]
	if before, err := selection.Current(); err != nil || before != (backendlaunch.Installation{BinaryPath: node.file.Llama.BinaryPath}) {
		t.Fatalf("selected before enabling = %+v (%v)", before, err)
	}
	node.enable(t)
	existing := node.onlyInstallation(t)
	digest := sha256.Sum256(fakeServerProgram(t))
	if existing.Origin != backendinventory.OriginExisting || existing.Version != "" || existing.Payloads[0].SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatalf("record = %+v", existing)
	}
	if existing.Executable != node.file.Llama.BinaryPath+programSuffix() {
		t.Fatalf("executable = %s, want the file that is started today", existing.Executable)
	}
	node.expectActive(t, existing)
	node.expectNoFilesLeft(t)
	var notInstalled *backendlaunch.NotInstalledError
	if _, err := node.manager.Selections()[backendkind.SDServer].Current(); !errors.As(err, &notInstalled) {
		t.Fatalf("a backend without a binary = %v", err)
	}
}

func TestTheVersionComesFromTheUpdaterOnlyWhenTheHashFits(t *testing.T) {
	digest := sha256.Sum256(fakeServerProgram(t))
	for name, test := range map[string]struct{ sha256, url, wantVersion, wantURL string }{
		"same file":         {hex.EncodeToString(digest[:]), "https://example.com/llama.zip", "b13655", "https://example.com/llama.zip"},
		"link with a token": {hex.EncodeToString(digest[:]), "https://example.com/llama.zip?token=secret", "b13655", ""},
		"replaced file":     {"0000", "https://example.com/llama.zip", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			node := newNodeWithConfiguredLlama(t)
			metadata, err := json.Marshal(map[string]string{"release_tag": "b13655", "release_id": "7", "binary_sha256": test.sha256, "url": test.url})
			if err != nil {
				t.Fatal(err)
			}
			writeProgram(t, filepath.Join(node.file.Llama.DataDir, "llama-server-update.json"), metadata)
			node.enable(t)
			if existing := node.onlyInstallation(t); existing.Version != test.wantVersion || existing.SourceURL != test.wantURL {
				t.Fatalf("record = %+v", existing)
			}
		})
	}
}

func TestAChangedExistingBinaryIsShownButStillStarts(t *testing.T) {
	node := newNodeWithConfiguredLlama(t)
	node.enable(t)
	existing := node.onlyInstallation(t)
	writeProgram(t, existing.Executable, append(fakeServerProgram(t), 0))
	node = node.restarted(t)
	node.expectState(t, existing, backendinventory.FilesChanged)
	node.expectActive(t, existing)
	managed := node.install(t, "b1")
	node.activate(t, managed)
	node.activate(t, existing)
	node.expectActive(t, existing)
}

func TestSwitchingOffAndOnAgain(t *testing.T) {
	node := newNodeWithConfiguredLlama(t)
	node.enable(t)
	existing := node.onlyInstallation(t)
	selection := node.manager.Selections()[backendkind.LlamaServer]
	configured := backendlaunch.Installation{BinaryPath: node.file.Llama.BinaryPath}

	if _, err := node.manager.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if selected, err := selection.Current(); err != nil || selected != configured {
		t.Fatalf("selected after switching off = %+v (%v), want config.yaml", selected, err)
	}
	if err := node.tryInstall(t, uploadOf("b1", contentPayload("llama-server", fakeServerProgram(t)))); !errors.Is(err, backendsettings.ErrDisabled) {
		t.Fatalf("installing while switched off = %v", err)
	}
	node.enable(t)
	if again := node.onlyInstallation(t); again.ID != existing.ID {
		t.Fatalf("the same file was recorded twice: %+v", again)
	}

	managed := node.install(t, "b2")
	node.activate(t, managed)
	if _, err := node.manager.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	node = node.restarted(t)
	if selected, err := node.manager.Selections()[backendkind.LlamaServer].Current(); err != nil || selected != configured {
		t.Fatalf("selected after a restart = %+v (%v), want config.yaml", selected, err)
	}
	node.enable(t)
	node.expectActive(t, managed)
}

func TestABinaryReplacedWhileSwitchedOffBecomesANewRecord(t *testing.T) {
	node := newNodeWithConfiguredLlama(t)
	node.enable(t)
	old := node.onlyInstallation(t)
	if _, err := node.manager.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	writeProgram(t, old.Executable, append(fakeServerProgram(t), 0))
	node.enable(t)
	history, err := node.inventory.Read().Installations(t.Context())
	if err != nil || len(history) != 2 {
		t.Fatalf("history = %+v (%v)", history, err)
	}
	node.expectActive(t, history[0])
	node.expectState(t, old, backendinventory.FilesChanged)
}

func TestTheForceSwitchRefusesEverything(t *testing.T) {
	directory := t.TempDir()
	node := newNode(t, directory)
	node.enable(t)
	node.activate(t, node.install(t, "b1"))
	node.stop(t)
	file := nodeConfig(directory)
	file.Backend.ForceDisableBackendManagement = true
	forced := newNodeWithConfig(t, directory, file)
	if selected, err := forced.manager.Selections()[backendkind.LlamaServer].Current(); err != nil || selected.BinaryPath != file.Llama.BinaryPath {
		t.Fatalf("selected = %+v (%v), want config.yaml", selected, err)
	}
	if err := forced.tryInstall(t, uploadOf("b2", contentPayload("llama-server", fakeServerProgram(t)))); !errors.Is(err, backendsettings.ErrLocked) {
		t.Fatalf("installing = %v", err)
	}
	if _, err := forced.manager.Enable(t.Context()); !errors.Is(err, backendsettings.ErrLocked) {
		t.Fatalf("enabling = %v", err)
	}
}

func TestAManagementFolderReplacedByALinkIsNotUsed(t *testing.T) {
	node := newEnabledNode(t)
	active := node.install(t, "b1")
	node.activate(t, active)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Rename(node.file.Backend.ManagementDir, outside); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, outside, node.file.Backend.ManagementDir)
	before := contentsOf(t, outside)

	if err := node.tryInstall(t, uploadOf("b2", contentPayload("llama-server", fakeServerProgram(t)))); err == nil {
		t.Error("an installation was written through the link")
	}
	if err := node.tryActivate(t, active); err == nil {
		t.Error("a program behind the link was activated")
	}
	if err := node.prepareStart(t); err == nil {
		t.Error("a program behind the link may start")
	}
	if after := contentsOf(t, outside); len(after) != len(before) {
		t.Errorf("files behind the link changed: %d, they were %d", len(after), len(before))
	}
}
