package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/modelstate"
)

func twoSettledDecisionConfigs() map[string]string {
	return map[string]string{
		"da": `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef","contextsize":4096}`,
		"db": `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef","contextsize":8192}`,
	}
}

func postSystemOneExpectingModel(t *testing.T, node registryBackedDecisionNode, body string, wantModel string) {
	t.Helper()
	recorder := postDecisionRequest(node.service, pathSystemOne, body, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("request %s: status=%d body=%s, want 200 from %s", body, recorder.Code, recorder.Body.String(), wantModel)
	}
	bodies := node.requests.bodies(pathSystemOne)
	if len(bodies) == 0 || !strings.Contains(bodies[len(bodies)-1], `"model":"`+wantModel+`"`) {
		t.Fatalf("request %s: backend received %q, want the last body to name %s", body, bodies, wantModel)
	}
}

func newSeparateRuntimeOverrideStore(t *testing.T, modelID string) *modelstate.Store {
	t.Helper()
	store, err := modelstate.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	settings := modelstate.SeparateRuntimeSettings{RunSeparate: true, UnloadTriggers: []string{"none"}}
	if err := store.SetSeparateRuntime(context.Background(), modelID, settings); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestSelectorlessSystemOnePrefersSettledLoadedLocalModel(t *testing.T) {
	node := newRegistryBackedDecisionService(t, twoSettledDecisionConfigs())
	postSystemOneExpectingModel(t, node, `{"model":"db","questions":{}}`, "db")
	reloadsAfterNamedLoad := node.text.reloads.Load()

	postSystemOneExpectingModel(t, node, `{"questions":{}}`, "db")

	if reloads := node.text.reloads.Load(); reloads != reloadsAfterNamedLoad {
		t.Fatalf("selectorless request switched the runtime: reloads %d -> %d", reloadsAfterNamedLoad, reloads)
	}
}

func TestSelectorlessSystemOneSeesSeparatePoolDecisionModel(t *testing.T) {
	store := newSeparateRuntimeOverrideStore(t, "db")
	node := newRegistryBackedDecisionService(t, twoSettledDecisionConfigs(), withSeparatePool(), withModelState(store))
	postSystemOneExpectingModel(t, node, `{"model":"db","questions":{}}`, "db")
	if node.separate.reloads.Load() != 1 || node.text.reloads.Load() != 0 {
		t.Fatalf("db did not load into the separate pool: separate reloads=%d shared reloads=%d", node.separate.reloads.Load(), node.text.reloads.Load())
	}

	postSystemOneExpectingModel(t, node, `{"questions":{}}`, "db")

	if node.separate.reloads.Load() != 1 || node.text.reloads.Load() != 0 {
		t.Fatalf("selectorless request loaded a config: separate reloads=%d shared reloads=%d", node.separate.reloads.Load(), node.text.reloads.Load())
	}
}

func TestSelectorlessSelectionDoesNotProbeBackendHealth(t *testing.T) {
	node := newRegistryBackedDecisionService(t, twoSettledDecisionConfigs())
	postSystemOneExpectingModel(t, node, `{"model":"db","questions":{}}`, "db")
	node.text.blockHealthProbe.Store(true)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, pathSystemOne, strings.NewReader(`{"questions":{}}`))
	selection := make(chan string, 1)

	go func() {
		selected, _, _ := node.service.automaticModelSelector(request)
		selection <- selected
	}()

	select {
	case selected := <-selection:
		if selected != "db" {
			t.Fatalf("selected %q, want the loaded db", selected)
		}
	case <-time.After(time.Second):
		t.Fatal("selectorless selection waited on the backend health probe")
	}
}

func TestSettledRuntimeConfigsSkipSwitchingRuntime(t *testing.T) {
	node := newRegistryBackedDecisionService(t, twoSettledDecisionConfigs())
	postSystemOneExpectingModel(t, node, `{"model":"da","questions":{}}`, "da")
	switchStarted := make(chan struct{})
	finishSwitch := make(chan struct{})
	node.text.onReload = func(string) {
		close(switchStarted)
		<-finishSwitch
	}
	switched := make(chan int, 1)

	go func() {
		switched <- postDecisionRequest(node.service, pathSystemOne, `{"model":"db","questions":{}}`, nil).Code
	}()

	select {
	case <-switchStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("named db request never started switching the runtime")
	}
	if settled := node.service.settledRuntimeConfigs(); len(settled) != 0 {
		t.Errorf("settled configs during a switch = %v, want none", settled)
	}
	loaded := node.service.selectionLoaded(pathSystemOne)
	for _, model := range node.registry.Models() {
		if loaded(model) {
			t.Errorf("%s counts as loaded while the runtime is switching", model.PublicID)
		}
	}
	close(finishSwitch)
	if status := <-switched; status != http.StatusOK {
		t.Fatalf("named db request status=%d", status)
	}
	if !node.service.settledRuntimeConfigs().holds(BackendModeLlamaSDCPP, readinessText, "db.kcpps") {
		t.Fatalf("settled configs after the switch = %v, want db.kcpps on the text runtime", node.service.settledRuntimeConfigs())
	}
}
