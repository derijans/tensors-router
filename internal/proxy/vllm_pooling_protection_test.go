package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/memoryfit"
)

const (
	vllmSeparatePoolingConfig     = `{"router_run_separate":true,"backend_mode":"vllm","vllm":{"runner":"pooling","task":"classification"}}`
	vllmNextSeparatePoolingConfig = `{"router_run_separate":true,"backend_mode":"vllm","vllm":{"runner":"pooling","task":"classification"},"router_unload_policy":"embeddings"}`
	vllmIdleSeparatePoolingConfig = `{"router_run_separate":true,"backend_mode":"vllm","vllm":{"runner":"pooling","task":"classification"},"router_idle_unload_seconds":5}`
)

func vllmGenerateConfigWithUnloadPolicy(policy string) string {
	return `{"backend_mode":"vllm","vllm":{"task":"generate"},"router_unload_policy":"` + policy + `"}`
}

func vllmPoolingRuntime(t *testing.T, service *Service) (*backendRuntime, *fakeBackend) {
	t.Helper()
	family := service.backendFamilies[BackendModeVLLM]
	if family == nil || family.embeddingsRuntime == family.textRuntime {
		t.Fatal("vLLM family has no distinct pooling runtime")
	}
	backend, ok := family.embeddingsRuntime.backend.(*fakeBackend)
	if !ok {
		t.Fatalf("pooling runtime backend is %T", family.embeddingsRuntime.backend)
	}
	return family.embeddingsRuntime, backend
}

func loadedFilename(runtime *backendRuntime) string {
	_, filename := runtime.state.loadedModel()
	return filename
}

func loadSeparatePoolingConfig(t *testing.T, service *Service, modelID string) {
	t.Helper()
	postRouterLoad(t, service, `{"model":"`+modelID+`"}`)
	runtime, _ := vllmPoolingRuntime(t, service)
	if held := loadedFilename(runtime); held != modelID+".kcpps" {
		t.Fatalf("pooling runtime holds %q after loading %s", held, modelID)
	}
}

func TestOtherConfigsUnloadPolicyLeavesVLLMPoolingRuntime(t *testing.T) {
	for _, policy := range []string{"embeddings", "all"} {
		service, _ := newRegistryBackedVLLMDecisionService(t, map[string]string{
			"pool": vllmSeparatePoolingConfig,
			"chat": vllmGenerateConfigWithUnloadPolicy(policy),
		})
		loadSeparatePoolingConfig(t, service, "pool")

		postRouterLoad(t, service, `{"model":"chat"}`)

		runtime, backend := vllmPoolingRuntime(t, service)
		if unloads := backend.unloads.Load(); unloads != 0 {
			t.Fatalf("policy %s: pooling runtime unloaded %d times by another config's unload policy", policy, unloads)
		}
		if held := loadedFilename(runtime); held != "pool.kcpps" {
			t.Fatalf("policy %s: pooling runtime holds %q, want pool.kcpps", policy, held)
		}
	}
}

func TestAnotherSeparatePoolingConfigStillTakesVLLMPoolingRuntime(t *testing.T) {
	service, _ := newRegistryBackedVLLMDecisionService(t, map[string]string{
		"pool":      vllmSeparatePoolingConfig,
		"pool-next": vllmNextSeparatePoolingConfig,
	})
	loadSeparatePoolingConfig(t, service, "pool")

	loadSeparatePoolingConfig(t, service, "pool-next")
}

func TestExplicitUnloadStillUnloadsVLLMPoolingRuntime(t *testing.T) {
	service, _ := newRegistryBackedVLLMDecisionService(t, map[string]string{"pool": vllmSeparatePoolingConfig})
	loadSeparatePoolingConfig(t, service, "pool")

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/router/v1/unload", strings.NewReader(`{"target":"embeddings"}`))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unload status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	runtime, backend := vllmPoolingRuntime(t, service)
	if backend.unloads.Load() != 1 || loadedFilename(runtime) != "" {
		t.Fatalf("pooling runtime unloads=%d holds %q, want one unload and nothing held", backend.unloads.Load(), loadedFilename(runtime))
	}
}

func TestIdleUnloadStillUnloadsVLLMPoolingRuntime(t *testing.T) {
	service, _ := newRegistryBackedVLLMDecisionService(t, map[string]string{"pool": vllmIdleSeparatePoolingConfig})
	clock := &idleTestClock{}
	service.idleUnloads.now = clock.now
	loadSeparatePoolingConfig(t, service, "pool")

	clock.advance(time.Minute)
	service.idleUnloads.sweep(context.Background())

	runtime, backend := vllmPoolingRuntime(t, service)
	if backend.unloads.Load() != 1 || loadedFilename(runtime) != "" {
		t.Fatalf("pooling runtime unloads=%d holds %q, want one idle unload", backend.unloads.Load(), loadedFilename(runtime))
	}
}

func TestMemoryFitDoesNotPlanToFreeVLLMPoolingRuntime(t *testing.T) {
	for _, policy := range []string{"embeddings", "all"} {
		service, _ := newRegistryBackedVLLMDecisionService(t, map[string]string{
			"pool": vllmSeparatePoolingConfig,
			"chat": vllmGenerateConfigWithUnloadPolicy(policy),
		})
		loadSeparatePoolingConfig(t, service, "pool")
		poolingRuntime, _ := vllmPoolingRuntime(t, service)

		replaced := service.runtimesReplacedBy(memoryFitTarget{filename: "chat.kcpps", combo: memoryfit.Combo{BackendMode: BackendModeVLLM}})

		if slices.Contains(replaced, poolingRuntime) {
			t.Fatalf("policy %s: memory fit plans to free the pooling runtime holding pool.kcpps", policy)
		}
		if !slices.Contains(replaced, service.backendFamilies[BackendModeVLLM].textRuntime) {
			t.Fatalf("policy %s: memory fit no longer plans to replace the generation runtime", policy)
		}
	}
}
