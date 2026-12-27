package proxy

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/catalog"
	"tensors-router/internal/kobold"
	"tensors-router/internal/native"
)

type replacementNode struct {
	t             *testing.T
	service       *Service
	installations *fakeInstallations
	selections    map[string]*backendlaunch.Selection
	extraArgs     *atomic.Pointer[[]string]
	wrapper       *atomic.Pointer[string]
	saved         atomic.Int32
}

func (node *replacementNode) wrapperPath() string { return *node.wrapper.Load() }

type nodeLaunchProfiles struct {
	selection *backendlaunch.Selection
	extraArgs *atomic.Pointer[[]string]
	wrapper   *atomic.Pointer[string]
}

type koboldNodeProfiles nodeLaunchProfiles

func (profiles koboldNodeProfiles) CurrentLaunchProfile() (kobold.LaunchProfile, error) {
	installation, err := profiles.selection.Current()
	return kobold.LaunchProfile{InstallationID: installation.ID, BinaryPath: installation.BinaryPath, WrapperPath: *profiles.wrapper.Load(), ExtraArgs: *profiles.extraArgs.Load()}, err
}

type nativeNodeProfiles nodeLaunchProfiles

func (profiles nativeNodeProfiles) CurrentLaunchProfile() (native.LaunchProfile, error) {
	installation, err := profiles.selection.Current()
	return native.LaunchProfile{InstallationID: installation.ID, BinaryPath: installation.BinaryPath, WrapperPath: *profiles.wrapper.Load(), ExtraArgs: *profiles.extraArgs.Load()}, err
}

func newReplacementNode(t *testing.T, defaultMode string, drainTimeout time.Duration, configs map[string]string, options ...separateLaneOption) *replacementNode {
	t.Helper()
	settings := separateLaneSettings{}
	for _, option := range options {
		option(&settings)
	}
	configDir := t.TempDir()
	for modelID, content := range configs {
		writeProxyTestConfig(t, configDir, modelID, content)
	}
	node := &replacementNode{
		t:             t,
		installations: newFakeInstallations(t),
		selections:    map[string]*backendlaunch.Selection{},
		extraArgs:     &atomic.Pointer[[]string]{},
		wrapper:       &atomic.Pointer[string]{},
	}
	node.extraArgs.Store(&[]string{})
	node.wrapper.Store(new(string))
	sources := map[string]BackendInstallationSource{}
	for _, kind := range backendkind.All() {
		node.selections[kind.ID] = backendlaunch.NewSelection(kind.DisplayName)
		sources[kind.ID] = node.selections[kind.ID]
	}

	koboldConfig := kobold.ProcessConfig{BackendURL: "http://127.0.0.1:0", ConfigDir: configDir, DataDir: t.TempDir(), LaunchProfiles: koboldNodeProfiles{node.selections[backendIDKoboldCPP], node.extraArgs, node.wrapper}}
	nativeConfig := func(backendID string) native.ProcessConfig {
		return native.ProcessConfig{BackendURL: "http://127.0.0.1:0", ConfigDir: configDir, DataDir: t.TempDir(), LaunchProfiles: nativeNodeProfiles{node.selections[backendID], node.extraArgs, node.wrapper}}
	}
	koboldManager := managerOrFatal(t)(kobold.NewManager(koboldConfig))
	llamaManager := managerOrFatal(t)(native.NewLlamaManager(nativeConfig(backendIDLlamaServer)))
	imageManager := managerOrFatal(t)(native.NewSDCPPManager(nativeConfig(backendIDSDServer)))
	node.service = NewService(ServiceConfig{
		BackendMode: defaultMode,
		BackendFamilies: map[string]BackendFamilyConfig{
			BackendModeKobold: {
				TextBackend: koboldManager, ImageBackend: koboldManager,
				Start: koboldManager.(*kobold.Manager).Start, StopPrimary: koboldManager.(*kobold.Manager).Stop,
				SeparateBackend: func(string, SeparatePoolLane) (Backend, error) { return kobold.NewManager(koboldConfig) },
			},
			BackendModeLlamaSDCPP: {
				TextBackend: llamaManager, ImageBackend: imageManager,
				SeparateBackend: func(string, SeparatePoolLane) (Backend, error) {
					return native.NewLlamaManager(nativeConfig(backendIDLlamaServer))
				},
			},
		},
		BackendInstallations: sources,
		DrainTimeout:         drainTimeout,
		ModelStateStore:      settings.store,
		Catalog:              catalog.New(configDir),
		ConfigDir:            configDir,
		Logger:               log.New(io.Discard, "", 0),
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), backendEventTimeout)
		defer cancel()
		if err := node.service.Close(ctx); err != nil {
			t.Errorf("service close: %v", err)
		}
		for _, backend := range []Backend{llamaManager, imageManager} {
			_ = backend.Unload(ctx)
		}
		_ = koboldManager.(*kobold.Manager).Stop(ctx)
	})
	return node
}

func managerOrFatal(t *testing.T) func(Backend, error) Backend {
	return func(backend Backend, err error) Backend {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return backend
	}
}

func (node *replacementNode) use(backendID string, installation backendlaunch.Installation) {
	node.selections[backendID].Select(installation)
}

func (node *replacementNode) switchTo(backendID string, installation backendlaunch.Installation) backendlaunch.Change {
	return backendlaunch.SwitchInstallation(node.selections[backendID], installation, func(context.Context) error {
		node.saved.Add(1)
		return nil
	})
}

func (node *replacementNode) replaceAsync(ctx context.Context, backendID string, installation backendlaunch.Installation) <-chan error {
	done := make(chan error, 1)
	go func() { done <- node.service.ReplaceBackend(ctx, backendID, node.switchTo(backendID, installation)) }()
	return done
}

func (node *replacementNode) postAsync(path string, model string) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- node.post(path, model) }()
	return done
}

func (node *replacementNode) post(path string, model string) *httptest.ResponseRecorder {
	body := `{"model":"` + model + `","messages":[{"role":"user","content":"hi"}]}`
	if path == imageRequestPath {
		body = `{"sd_model_checkpoint":"` + model + `","prompt":"cat"}`
	}
	return postDecisionRequest(node.service, path, body, nil)
}

func (node *replacementNode) runtime(backendID string) *backendRuntime {
	node.t.Helper()
	runtime, err := node.service.sharedRuntimeForBackend(backendID)
	if err != nil {
		node.t.Fatal(err)
	}
	return runtime
}

func (node *replacementNode) awaitWaiters(backendID string, count int) {
	node.t.Helper()
	state := node.runtime(backendID).state
	awaitCondition(node.t, "the runtime queue has the expected length", func() bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		return state.queuedWaitersLocked() == count
	})
}

func (node *replacementNode) expectSelected(backendID string, want backendlaunch.Installation) {
	node.t.Helper()
	if got, err := node.selections[backendID].Current(); err != nil || got != want {
		node.t.Fatalf("selected installation = %v (%v), want %v", got, err, want)
	}
}

func (node *replacementNode) expectRunning(backendID string, want ...backendlaunch.Installation) {
	node.t.Helper()
	running := node.service.RunningBackendInstallations(backendID)
	if !slices.Equal(running, want) {
		node.t.Fatalf("running installations = %v, want %v", running, want)
	}
}

func expectServedBy(t *testing.T, response <-chan *httptest.ResponseRecorder, installation backendlaunch.Installation) {
	t.Helper()
	recorder := awaitWithin(t, "the response", response)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "served by "+installation.ID) {
		t.Fatalf("status=%d body=%s, want an answer from %s", recorder.Code, recorder.Body.String(), installation.ID)
	}
}

func awaitWithin[T any](t *testing.T, description string, results <-chan T) T {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(backendEventTimeout):
		t.Fatalf("timed out waiting for %s", description)
		panic("unreachable")
	}
}

const (
	chatRequestPath  = "/v1/chat/completions"
	imageRequestPath = "/sdapi/v1/txt2img"
)
