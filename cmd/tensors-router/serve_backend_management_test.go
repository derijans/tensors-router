package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/vllm"
)

func (site serveSite) startRouter(t *testing.T, companions ...vllm.Service) *serveRuntime {
	t.Helper()
	runtime := site.openRuntime(t)
	ctx := t.Context()
	runtime.prepareBackendManagement(ctx)
	if err := runtime.startMCP(); err != nil {
		t.Fatal(err)
	}
	models, err := runtime.discoverModels()
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(runtime.openAssetIndex(), runtime.openCredentials(ctx), runtime.registerLocalModels(ctx, models)); err != nil {
		t.Fatal(err)
	}
	runtime.connectCluster()
	for _, companion := range companions {
		runtime.vllm = companion
	}
	if err := runtime.createBackendFamilies(); err != nil {
		t.Fatal(err)
	}
	runtime.startRouter(make(chan struct{}, 1))
	return runtime
}

func buildFakeLlamaServer(t *testing.T) []byte {
	t.Helper()
	program := filepath.Join(t.TempDir(), "llama-server.exe")
	if output, err := exec.Command("go", "build", "-o", program, "../../internal/proxy/testdata/fakebackend").CombinedOutput(); err != nil {
		t.Fatalf("build the fake backend: %v: %s", err, output)
	}
	content, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func awaitOperation(t *testing.T, operation *backendmanagement.Operation, err error) error {
	t.Helper()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	return operation.Wait(ctx)
}

func installAndUse(t *testing.T, runtime *serveRuntime, version string, program []byte) string {
	t.Helper()
	operation, err := runtime.backendManagement.Install(backendmanagement.InstallRequest{
		BackendID:  backendkind.LlamaServer,
		Provenance: backendinventory.Provenance{Version: version, Origin: backendinventory.OriginUploaded, Trust: backendinventory.TrustUploaded},
		Payload: backendmanagement.Payload{FileName: "llama-server", SizeBytes: int64(len(program)), Open: func(context.Context) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(program)), nil
		}},
		Activate: true,
	})
	if err := awaitOperation(t, operation, err); err != nil {
		t.Fatal(err)
	}
	return operation.Progress().InstallationID
}

func activateInstallation(t *testing.T, runtime *serveRuntime, id string) {
	t.Helper()
	operation, err := runtime.backendManagement.Activate(t.Context(), backendkind.LlamaServer, id)
	if err := awaitOperation(t, operation, err); err != nil {
		t.Fatal(err)
	}
}

func deleteInstallationFiles(t *testing.T, runtime *serveRuntime, id string) error {
	t.Helper()
	operation, err := runtime.backendManagement.DeleteFiles(t.Context(), backendkind.LlamaServer, id)
	return awaitOperation(t, operation, err)
}

func expectModelServedBy(t *testing.T, runtime *serveRuntime, id string) {
	t.Helper()
	if err := runtime.router.PreloadModel(t.Context(), "text"); err != nil {
		t.Fatal(err)
	}
	running := runtime.router.RunningBackendInstallations(backendkind.LlamaServer)
	if len(running) != 1 || running[0].ID != id {
		t.Fatalf("running = %+v, want %s", running, id)
	}
}

func TestAFakeLlamaBackendGoesThroughItsWholeLife(t *testing.T) {
	site := newServeSite(t, "backend:\n  mode: \"llama_sdcpp\"\nllama:\n  backend_url: \"http://127.0.0.1:0\"\nsdcpp:\n  backend_url: \"http://127.0.0.1:0\"\nwhispercpp:\n  backend_url: \"http://127.0.0.1:0\"\n")
	if err := os.WriteFile(filepath.Join(site.directory, "kcpps", "text.kcpps"), []byte(`{"model_param":"text.gguf"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	program := buildFakeLlamaServer(t)
	runtime := site.startRouter(t)
	if _, err := runtime.backendManagement.Enable(t.Context()); err != nil {
		t.Fatal(err)
	}

	first := installAndUse(t, runtime, "b1", program)
	expectModelServedBy(t, runtime, first)
	second := installAndUse(t, runtime, "b2", program)
	expectModelServedBy(t, runtime, second)
	if err := deleteInstallationFiles(t, runtime, second); !errors.Is(err, backendmanagement.ErrInstallationActive) {
		t.Fatalf("deleting the running backend = %v", err)
	}
	activateInstallation(t, runtime, first)
	expectModelServedBy(t, runtime, first)
	if err := deleteInstallationFiles(t, runtime, second); err != nil {
		t.Fatal(err)
	}
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}

	restarted := site.startRouter(t)
	expectModelServedBy(t, restarted, first)
	history, err := backendinventory.NewStore(restarted.stores.handle.DB(), restarted.stores.handle.Reader()).Read().Installation(t.Context(), second)
	if err != nil || history.FileState != backendinventory.FilesDeleted {
		t.Fatalf("history = %+v (%v)", history, err)
	}
}

func TestTheRouterStartsWhenTheActiveBackendWasChanged(t *testing.T) {
	site := newServeSite(t, "")
	program := buildFakeLlamaServer(t)
	runtime := site.startRouter(t)
	if _, err := runtime.backendManagement.Enable(t.Context()); err != nil {
		t.Fatal(err)
	}
	installAndUse(t, runtime, "b1", program)
	selected, err := runtime.launchProfiles.installations[backendkind.LlamaServer].Current()
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(selected.BinaryPath, append(program, 0), 0o700); err != nil {
		t.Fatal(err)
	}

	restarted := site.startRouter(t)
	var unusable *backendmanagement.UnusableFilesError
	if _, err := restarted.launchProfiles.installations[backendkind.LlamaServer].Current(); !errors.As(err, &unusable) {
		t.Fatalf("a changed backend can be started: %v", err)
	}
	repaired := installAndUse(t, restarted, "b1", program)
	if selected, err = restarted.launchProfiles.installations[backendkind.LlamaServer].Current(); err != nil || selected.ID != repaired {
		t.Fatalf("selected = %+v (%v), want the repaired installation", selected, err)
	}
}
