package proxy

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

func settledSeparatePoolConfigSet(service *Service) settledRuntimeConfigs {
	configs := settledRuntimeConfigs{}
	for _, config := range service.settledSeparatePoolConfigs() {
		configs[config] = struct{}{}
	}
	return configs
}

func TestSelectorlessSystemOneSeesFileResidentDecisionModel(t *testing.T) {
	configs := twoSettledDecisionConfigs()
	configs["db"] = `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef","contextsize":8192,"router_run_separate":true}`
	node := newRegistryBackedDecisionService(t, configs, withSeparatePool())
	postSystemOneExpectingModel(t, node, `{"model":"db","questions":{}}`, "db")
	if node.separate.reloads.Load() != 1 || node.text.reloads.Load() != 0 {
		t.Fatalf("db did not load into the separate pool: separate reloads=%d shared reloads=%d", node.separate.reloads.Load(), node.text.reloads.Load())
	}

	postSystemOneExpectingModel(t, node, `{"questions":{}}`, "db")

	if node.separate.reloads.Load() != 1 || node.text.reloads.Load() != 0 {
		t.Fatalf("selectorless request loaded a config: separate reloads=%d shared reloads=%d", node.separate.reloads.Load(), node.text.reloads.Load())
	}
}

func TestSettledSeparatePoolConfigsReportsBothLanesOfMixedConfig(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{
		"mixed": `{"backend_mode":"llama_sdcpp","model_param":"clef.gguf","decision_type":"clef","embeddingsmodel":"embed.gguf","router_run_separate":true}`,
	})
	node.mustPost(t, pathSystemOne, `{"model":"mixed","questions":{}}`)
	node.mustPost(t, "/v1/embeddings", `{"model":"mixed","input":"x"}`)

	settled := settledSeparatePoolConfigSet(node.service)

	if len(settled) != 2 ||
		!settled.holds(BackendModeLlamaSDCPP, readinessText, "mixed.kcpps") ||
		!settled.holds(BackendModeLlamaSDCPP, readinessEmbeddings, "mixed.kcpps") {
		t.Fatalf("settled pool configs %v, want mixed.kcpps once on the text and once on the embeddings readiness", settled)
	}
}

func TestSettledSeparatePoolConfigsSkipEntryMidLoad(t *testing.T) {
	node := newSeparateLaneNode(t, []string{BackendModeLlamaSDCPP}, map[string]string{"resident": residentDecisionConfig})
	gate := node.factory.gate("resident")
	residentDone := node.postAsync(pathSystemOne, `{"model":"resident","questions":{}}`)
	resident := node.factory.awaitStartEntered("resident")
	reloadEntered := make(chan struct{})
	finishReload := make(chan struct{})
	resident.onReload = func(string) {
		close(reloadEntered)
		<-finishReload
	}
	close(gate)

	select {
	case <-reloadEntered:
	case <-time.After(gatedStartTimeout):
		t.Fatal("resident entry never started loading its config")
	}
	settledMidLoad := settledSeparatePoolConfigSet(node.service)
	close(finishReload)

	if len(settledMidLoad) != 0 {
		t.Errorf("settled pool configs while the entry loads = %v, want none", settledMidLoad)
	}
	if recorder := awaitResponse(t, residentDone); recorder.Code != http.StatusOK {
		t.Fatalf("resident request status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if settled := settledSeparatePoolConfigSet(node.service); !settled.holds(BackendModeLlamaSDCPP, readinessText, "resident.kcpps") {
		t.Fatalf("settled pool configs after the load = %v, want resident.kcpps on the text readiness", settled)
	}
}

func selectorlessAnswerBesideResidentEntryIsValid(status int, body string) bool {
	return selectorlessAnswerDuringSwitchIsValid(status, body) || status == http.StatusOK && strings.Contains(body, `"model":"dc"`)
}

func TestSelectorlessSelectionDuringConcurrentSwitchesBesideResidentEntry(t *testing.T) {
	configs := twoSettledDecisionConfigs()
	configs["dc"] = `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","decision_type":"clef","contextsize":2048,"router_run_separate":true}`
	node := newRegistryBackedDecisionService(t, configs, withSeparatePool())
	postSystemOneExpectingModel(t, node, `{"model":"dc","questions":{}}`, "dc")
	node.text.onReload = func(string) { time.Sleep(2 * time.Millisecond) }
	deadline := time.Now().Add(concurrentSwitchWindow)
	var workers sync.WaitGroup

	workers.Go(func() {
		for switchIndex := 0; time.Now().Before(deadline); switchIndex++ {
			modelID := []string{"da", "db"}[switchIndex%2]
			recorder := postDecisionRequest(node.service, pathSystemOne, `{"model":"`+modelID+`","questions":{}}`, nil)
			if recorder.Code != http.StatusOK {
				t.Errorf("named %s request status=%d body=%s", modelID, recorder.Code, recorder.Body.String())
			}
		}
	})
	for range 4 {
		workers.Go(func() {
			for time.Now().Before(deadline) {
				recorder := postDecisionRequest(node.service, pathSystemOne, `{"questions":{}}`, nil)
				if !selectorlessAnswerBesideResidentEntryIsValid(recorder.Code, recorder.Body.String()) {
					t.Errorf("selectorless request status=%d body=%s", recorder.Code, recorder.Body.String())
				}
			}
		})
	}
	workers.Wait()

	if reloads := node.separate.reloads.Load(); reloads != 1 {
		t.Fatalf("resident dc entry reloaded %d times, want 1", reloads)
	}
}

func TestRegistryModelSeparatesEmbeddingsFollowsAlias(t *testing.T) {
	dir := t.TempDir()
	writeProxyTestConfig(t, dir, "legacy", `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","embeddingsmodel":"embed.gguf","run_embed_separate":true}`)
	writeProxyTestConfig(t, dir, "current", `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","embeddingsmodel":"embed.gguf","router_run_separate":true}`)
	writeProxyTestConfig(t, dir, "shared", `{"backend_mode":"llama_sdcpp","model_param":"chat.gguf","embeddingsmodel":"embed.gguf"}`)
	catalogModels, err := catalog.New(dir).List()
	if err != nil {
		t.Fatal(err)
	}
	separates := map[string]bool{}
	for _, model := range cluster.LocalModelsWithBackendMode(catalogModels, registryBackedNodeID, "", cluster.SourceLocal, BackendModeLlamaSDCPP) {
		separates[model.PublicID] = registryModelSeparatesEmbeddings(model)
	}

	want := map[string]bool{"legacy": true, "current": true, "shared": false}
	for publicID, wantSeparate := range want {
		if separate, found := separates[publicID]; !found || separate != wantSeparate {
			t.Errorf("%s separates embeddings = %v (found %v), want %v", publicID, separate, found, wantSeparate)
		}
	}
}
