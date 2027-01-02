package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"tensors-router/internal/vllm"
)

type vllmInState struct {
	vllm.Service
	lifecycle string
	hangs     bool
}

func (service vllmInState) State(ctx context.Context) vllm.State {
	if service.hangs {
		<-ctx.Done()
		return vllm.State{Error: ctx.Err().Error()}
	}
	return vllm.State{LifecycleState: service.lifecycle}
}

func TestConversionIsOfferedOnlyWhereVLLMIsReady(t *testing.T) {
	for name, test := range map[string]struct {
		service vllm.Service
		ready   bool
	}{
		"ready":           {vllmInState{lifecycle: vllm.LifecycleReady}, true},
		"installing":      {vllmInState{lifecycle: vllm.LifecycleInitializing}, false},
		"failed":          {vllmInState{lifecycle: vllm.LifecycleFailed}, false},
		"no companion":    {nil, false},
		"companion hangs": {vllmInState{hangs: true}, false},
	} {
		t.Run(name, func(t *testing.T) {
			service := newConfigSavingService(t, BackendModeKobold, nil)
			service.vllm = test.service
			started := time.Now()

			availability := service.vllmAvailability(context.Background())

			if availability == nil || availability.Ready != test.ready {
				t.Fatalf("availability = %#v", availability)
			}
			if waited := time.Since(started); waited > vllmAvailabilityTimeLimit+time.Second {
				t.Fatalf("the model list waited %s", waited)
			}
		})
	}
}

func TestConvertedConfigIsListedAndNeverReplacesAnother(t *testing.T) {
	service := newConfigSavingService(t, BackendModeKobold, map[string]string{"old": `{"model_param":"/models/a.gguf"}`})
	deps := vllmConvertDeps{nodeBackendsDeps{service: service}}
	content := []byte(`{"backend_mode":"vllm","vllm":` + documentedVLLMSection + `}`)

	if err := deps.CreateConfig("old-vllm", content); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(inventoryOptions(t, service, "old-vllm")) {
		t.Fatal("the new config is not in the inventory")
	}
	for _, name := range []string{"old-vllm", "OLD-vllm"} {
		if err := deps.CreateConfig(name, content); !errors.Is(err, fs.ErrExist) {
			t.Errorf("%s: error = %v, want that it exists", name, err)
		}
	}
	taken, err := deps.TakenNames()
	if err != nil || !slices.Contains(taken, "old-vllm") || !slices.Contains(taken, "example-model") {
		t.Errorf("taken names = %v, error %v", taken, err)
	}
	if files, err := filepath.Glob(filepath.Join(service.configDir, "*")); err != nil || len(files) != 2 {
		t.Errorf("files = %v, error %v", files, err)
	}
	if old, err := os.ReadFile(filepath.Join(service.configDir, "old.kcpps")); err != nil || string(old) != `{"model_param":"/models/a.gguf"}` {
		t.Errorf("old config = %s, error %v", old, err)
	}
}

func TestConvertedConfigThatCannotLoadIsNotCreated(t *testing.T) {
	service := newConfigSavingService(t, BackendModeKobold, nil)
	deps := vllmConvertDeps{nodeBackendsDeps{service: service}}

	if err := deps.CreateConfig("broken", []byte(`{"backend_mode":"vllm","vllm":{}}`)); err == nil {
		t.Fatal("a config without a model was created")
	}
	if files, err := os.ReadDir(service.configDir); err != nil || len(files) != 0 {
		t.Fatalf("files = %v, error %v", files, err)
	}
}
