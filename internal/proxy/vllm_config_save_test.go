package proxy

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tensors-router/internal/mcp"
)

const configSavePath = "/router/v1/site/config-file/apply"

const documentedVLLMSection = `{
  "snapshot": {"repository": "organization/model", "revision": "main", "path": "/models/snapshots/model", "tree_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
  "runner": "generate",
  "task": "generate",
  "served_names": ["example-model"],
  "static_adapters": [{"name": "adapter", "path": "/models/adapter", "tree_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}],
  "settings": {"dtype": "auto", "max_model_length": 8192, "gpu_memory_utilization": 0.9, "tensor_parallel_size": 1, "max_number_sequences": 64, "max_num_active_seqs": 32, "enable_chunked_prefill": true, "enable_extensible_kv_cache": false},
  "serve_args": ["--max-log-len", "100"],
  "trust_remote_code": false,
  "trust_request_mm_kwargs": false,
  "external_tool_servers": []
}`

func newConfigSavingService(t *testing.T, globalMode string, configs map[string]string) *Service {
	t.Helper()
	config := newRegistryBackedServiceConfig(t, configs, globalMode)
	reconciler, err := mcp.NewReconciler(mcp.Config{Enabled: true, Directory: t.TempDir(), ConfigDir: config.ConfigDir})
	if err != nil {
		t.Fatal(err)
	}
	config.MCPReconciler = reconciler
	return startRegistryBackedService(t, config, nil, nil)
}

func configSaveRequest(id string, options string) string {
	return `{"id":"` + id + `","overwrite":true,"options":` + options + `}`
}

func decodedJSON(t *testing.T, content []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(content, &value); err != nil {
		t.Fatalf("decode %s: %v", content, err)
	}
	return value
}

func inventoryOptions(t *testing.T, service *Service, id string) []byte {
	t.Helper()
	for _, model := range service.registry.Models() {
		if model.LocalID == id {
			options, err := json.Marshal(model.Options)
			if err != nil {
				t.Fatal(err)
			}
			return options
		}
	}
	t.Fatalf("the inventory does not list %q", id)
	return nil
}

func TestSavedVLLMConfigReopensUnchanged(t *testing.T) {
	options := `{"backend_mode":"vllm","router_unload_policy":["all"],"vllm":` + documentedVLLMSection + `}`
	service := newConfigSavingService(t, BackendModeKobold, nil)

	if response := postJSON(service, configSavePath, configSaveRequest("tiny", options)); response.Code != http.StatusOK {
		t.Fatalf("create: status = %d, body = %s", response.Code, response.Body)
	}
	reopened := inventoryOptions(t, service, "tiny")
	if response := postJSON(service, configSavePath, configSaveRequest("tiny", string(reopened))); response.Code != http.StatusOK {
		t.Fatalf("save again: status = %d, body = %s", response.Code, response.Body)
	}

	saved, err := os.ReadFile(filepath.Join(service.configDir, "tiny.kcpps"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := decodedJSON(t, saved), decodedJSON(t, []byte(options)); !reflect.DeepEqual(got, want) {
		t.Errorf("the saved config changed\ngot:  %v\nwant: %v", got, want)
	}
}

func TestVLLMConfigThatCannotLoadIsNotSaved(t *testing.T) {
	validSnapshot := `"snapshot":{"path":"/models/m","tree_digest":"` + strings.Repeat("a", 64) + `"}`
	cases := []struct {
		name       string
		globalMode string
		options    string
		reason     string
	}{
		{"switched without a section", BackendModeKobold, `{"backend_mode":"vllm","model_param":"/models/tiny-q4.gguf"}`, "tiny-q4.gguf"},
		{"no section under a global vLLM backend", BackendModeVLLM, `{"contextsize":4096}`, "the vllm section is missing"},
		{"empty section", BackendModeKobold, `{"backend_mode":"vllm","vllm":{}}`, "snapshot path and tree_digest are required"},
		{"unknown field", BackendModeKobold, `{"backend_mode":"vllm","vllm":{` + validSnapshot + `,"temperature":1}}`, `unknown field "temperature"`},
		{"wrong type", BackendModeKobold, `{"backend_mode":"vllm","vllm":{` + validSnapshot + `,"settings":{"max_model_length":"long"}}}`, "vllm.settings.max_model_length cannot be a string"},
		{"GGUF file as the snapshot", BackendModeKobold, `{"backend_mode":"vllm","vllm":{"snapshot":{"path":"/models/tiny-q4.gguf","tree_digest":"` + strings.Repeat("a", 64) + `"}}}`, "tiny-q4.gguf"},
		{"rejected option", BackendModeKobold, `{"backend_mode":"vllm","vllm":{` + validSnapshot + `,"serve_args":["--port","1"]}}`, "--port"},
		{"MCP servers", BackendModeKobold, `{"backend_mode":"vllm","vllm":{` + validSnapshot + `},"mcp_enabled":true,"mcp_servers":[{"name":"a","definition":{"command":"a"}}]}`, "vLLM does not support MCP"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			original := `{"backend_mode":"kobold","threads":1}`
			service := newConfigSavingService(t, testCase.globalMode, map[string]string{"edited": original})

			response := postJSON(service, configSavePath, configSaveRequest("edited", testCase.options))

			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), strings.ReplaceAll(testCase.reason, `"`, `\"`)) {
				t.Errorf("status = %d, body = %s, want the reason %q", response.Code, response.Body, testCase.reason)
			}
			kept, err := os.ReadFile(filepath.Join(service.configDir, "edited.kcpps"))
			if err != nil {
				t.Fatal(err)
			}
			if string(kept) != original {
				t.Errorf("a refused save changed the file to %s", kept)
			}
		})
	}
}
