package proxy

import (
	"net/http"
	"reflect"
	"testing"

	"tensors-router/internal/catalog"
)

func serviceWithOllamaDefaults(t *testing.T, family string, config string) (*Service, *capturedBackendRequests) {
	t.Helper()
	service, _ := newTestServiceWithRequestProfiles(t, http.NotFoundHandler(), map[string]string{"model": config}, catalog.RequestProfilePolicy{InjectGenerationDefaults: true, DefaultBackendMode: family})
	captured := &capturedBackendRequests{}
	service.client = chatTemplateTestClient(t, captured.record(t))
	return service, captured
}

func TestKoboldOllamaGenerateGetsDefaultsAtTopLevel(t *testing.T) {
	service, captured := serviceWithOllamaDefaults(t, "kobold", `{"model_param":"model.gguf","gendefaults":{"temperature":0.7,"rep_pen":1.1}}`)

	postToPath(t, service, pathOllamaGenerate, `{"model":"model","prompt":"hi","options":{"num_ctx":4096}}`)

	request := captured.all()[0]
	if request["rep_pen"] != 1.1 || request["temperature"] != 0.7 {
		t.Fatalf("request = %v, want KoboldCpp-spelled defaults at the top level, where KoboldCpp reads them", request)
	}
	if !reflect.DeepEqual(request["options"], map[string]any{"num_ctx": float64(4096)}) {
		t.Fatalf("options = %v, want the client's options unchanged", request["options"])
	}
}

func TestKoboldOllamaChatKeepsClientOptionsWithOverwrite(t *testing.T) {
	service, captured := serviceWithOllamaDefaults(t, "kobold", `{"model_param":"model.gguf","gendefaults":{"temperature":0.7},"gendefaultsoverwrite":true}`)

	postToPath(t, service, pathOllamaChat, `{"model":"model","stream":false,"messages":[],"options":{"temperature":0.1}}`)

	request := captured.all()[0]
	if request["temperature"] != 0.7 {
		t.Fatalf("request = %v, want the overwritten default at the top level", request)
	}
	if !reflect.DeepEqual(request["options"], map[string]any{"temperature": 0.1}) {
		t.Fatalf("options = %v, the router must not rewrite client options on KoboldCpp", request["options"])
	}
}

func TestLlamaOllamaGenerateGetsDefaultsInItsOptions(t *testing.T) {
	service, captured := serviceWithOllamaDefaults(t, "llama_sdcpp", `{"model_param":"model.gguf","gendefaults":{"temperature":1.0}}`)

	postToPath(t, service, pathOllamaGenerate, `{"model":"model","prompt":"hi","options":{"num_ctx":4096}}`)

	options, ok := captured.all()[0]["options"].(map[string]any)
	if !ok || options["temperature"] != 1.0 || options["num_ctx"] != float64(4096) {
		t.Fatalf("request = %v, want the defaults merged into options", captured.all()[0])
	}
}
