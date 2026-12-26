package backendmanagement

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/routerstore"
)

const operationTimeout = 60 * time.Second

func TestMain(m *testing.M) {
	if crashingInstall, requested := requestedCrash(); requested {
		crashingInstall.run()
	}
	code := m.Run()
	if fakeServerDirectory != "" {
		_ = os.RemoveAll(fakeServerDirectory)
	}
	os.Exit(code)
}

type node struct {
	manager   *Manager
	inventory *backendinventory.Store
	handle    *routerstore.Handle
	runtimes  *fakeRuntimes
	file      config.Config
	log       *bytes.Buffer
}

func nodeConfig(directory string) config.Config {
	file := config.Defaults()
	file.Backend.ManagementDir = filepath.Join(directory, "backends")
	file.Models.ConfigDir = filepath.Join(directory, "kcpps")
	file.Kobold.BinaryPath = filepath.Join(directory, "configured", "koboldcpp")
	file.Llama.BinaryPath = filepath.Join(directory, "configured", "llama-server")
	file.SDCPP.BinaryPath = filepath.Join(directory, "configured", "sd-server")
	file.WhisperCPP.BinaryPath = filepath.Join(directory, "configured", "whisper-server")
	file.Llama.DataDir = filepath.Join(directory, "llama-data")
	return file
}

func startNode(directory string, file config.Config) (*node, error) {
	ctx := context.Background()
	output := &bytes.Buffer{}
	handle, err := routerstore.Open(ctx, routerstore.Config{
		Path:    filepath.Join(directory, "store", "router.sqlite"),
		Modules: []routerstore.Module{backendsettings.SchemaModule{}, backendinventory.SchemaModule{}},
		Logger:  log.New(io.Discard, "", 0),
	})
	if err != nil {
		return nil, err
	}
	settings, err := backendsettings.Open(ctx, backendsettings.NewStore(handle.DB(), handle.Reader()), file)
	if err != nil {
		return nil, err
	}
	started := &node{handle: handle, inventory: backendinventory.NewStore(handle.DB(), handle.Reader()), file: file, log: output}
	started.manager = New(Config{Settings: settings, Inventory: started.inventory, RouterStart: file, Logger: log.New(output, "", 0)})
	started.runtimes = &fakeRuntimes{selections: started.manager.Selections(), running: map[string][]backendlaunch.Installation{}}
	return started, nil
}

func newNode(t *testing.T, directory string) *node {
	t.Helper()
	return newNodeWithConfig(t, directory, nodeConfig(directory))
}

func newNodeWithConfig(t *testing.T, directory string, file config.Config) *node {
	t.Helper()
	started, err := startNode(directory, file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { started.stop(t) })
	_ = started.prepareStart(t)
	started.manager.ConnectRuntimes(started.runtimes)
	return started
}

func newEnabledNode(t *testing.T) *node {
	t.Helper()
	started := newNode(t, t.TempDir())
	started.enable(t)
	return started
}

func (node *node) prepareStart(t *testing.T) error {
	t.Helper()
	return node.manager.PrepareStart(t.Context())
}

func (node *node) enable(t *testing.T) {
	t.Helper()
	if _, err := node.manager.Enable(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (node *node) stop(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
	defer cancel()
	if err := node.manager.Close(ctx); err != nil {
		t.Errorf("close: %v", err)
	}
	if err := node.handle.Close(); err != nil {
		t.Errorf("close the store: %v", err)
	}
}

func (node *node) restarted(t *testing.T) *node {
	t.Helper()
	node.stop(t)
	return newNodeWithConfig(t, filepath.Dir(node.file.Backend.ManagementDir), node.file)
}

func contentPayload(name string, content []byte) Payload {
	return Payload{FileName: name, SizeBytes: int64(len(content)), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(content)), nil
	}}
}

func uploadOf(version string, payload Payload) InstallRequest {
	return InstallRequest{BackendID: backendkind.LlamaServer, Payload: payload, Provenance: backendinventory.Provenance{
		Version: version, Origin: backendinventory.OriginUploaded, Trust: backendinventory.TrustUploaded,
	}}
}

func (node *node) finish(t *testing.T, operation *Operation, err error) error {
	t.Helper()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(t.Context(), operationTimeout)
	defer cancel()
	return operation.Wait(ctx)
}

func (node *node) tryInstall(t *testing.T, request InstallRequest) error {
	t.Helper()
	operation, err := node.manager.Install(request)
	return node.finish(t, operation, err)
}

func (node *node) install(t *testing.T, version string) backendinventory.Installation {
	t.Helper()
	return node.installPayload(t, uploadOf(version, contentPayload("llama-server.exe", fakeServerProgram(t))))
}

func (node *node) installPayload(t *testing.T, request InstallRequest) backendinventory.Installation {
	t.Helper()
	operation, err := node.manager.Install(request)
	if err := node.finish(t, operation, err); err != nil {
		t.Fatal(err)
	}
	return node.installation(t, operation.Progress().InstallationID)
}

func (node *node) installation(t *testing.T, id string) backendinventory.Installation {
	t.Helper()
	installation, err := node.inventory.Read().Installation(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return installation
}

func (node *node) tryActivate(t *testing.T, installation backendinventory.Installation) error {
	t.Helper()
	operation, err := node.manager.Activate(t.Context(), installation.BackendID, installation.ID)
	return node.finish(t, operation, err)
}

func (node *node) activate(t *testing.T, installation backendinventory.Installation) {
	t.Helper()
	if err := node.tryActivate(t, installation); err != nil {
		t.Fatal(err)
	}
}

func (node *node) tryDelete(t *testing.T, installation backendinventory.Installation) error {
	t.Helper()
	operation, err := node.manager.DeleteFiles(t.Context(), installation.BackendID, installation.ID)
	return node.finish(t, operation, err)
}

func (node *node) folderOf(installation backendinventory.Installation) string {
	return filepath.Join(node.file.Backend.ManagementDir, filepath.FromSlash(installation.Folder))
}

func (node *node) expectState(t *testing.T, installation backendinventory.Installation, want backendinventory.FileState) {
	t.Helper()
	if state := node.installation(t, installation.ID).FileState; state != want {
		t.Fatalf("file state of %s = %s, want %s", installation.Version, state, want)
	}
}

func (node *node) expectActive(t *testing.T, want backendinventory.Installation) {
	t.Helper()
	active, _, err := node.inventory.Read().Active(t.Context(), want.BackendID)
	if err != nil || active.InstallationID != want.ID {
		t.Fatalf("active = %+v (%v), want %s", active, err, want.ID)
	}
	selected, err := node.manager.Selections()[want.BackendID].Current()
	if err != nil || selected != node.manager.launchable(want) {
		t.Fatalf("selected = %+v (%v), want %s", selected, err, want.ID)
	}
}

func (node *node) events(t *testing.T) []backendinventory.Event {
	t.Helper()
	events, err := node.inventory.Read().Events(t.Context(), backendinventory.EventPage{BackendID: backendkind.LlamaServer, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func (node *node) expectNewestEvent(t *testing.T, action backendinventory.Action, result backendinventory.Result) backendinventory.Event {
	t.Helper()
	events := node.events(t)
	if len(events) == 0 || events[0].Action != action || events[0].Result != result {
		t.Fatalf("events = %+v, want the newest to be %s %s", events, action, result)
	}
	return events[0]
}

func (node *node) filesBelowManagementDir(t *testing.T) []string {
	t.Helper()
	files := []string{}
	err := filepath.WalkDir(node.file.Backend.ManagementDir, func(path string, entry fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func (node *node) expectNoFilesLeft(t *testing.T) {
	t.Helper()
	if files := node.filesBelowManagementDir(t); len(files) != 0 {
		t.Fatalf("files were left behind: %v", files)
	}
}

func contentsOf(t *testing.T, folder string) map[string]string {
	t.Helper()
	contents := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		contents[path] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func programSuffix() string {
	if runtime.GOOS == "windows" {
		return windowsProgramSuffix
	}
	return ""
}
