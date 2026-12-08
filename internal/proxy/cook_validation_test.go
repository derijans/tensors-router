package proxy

import (
	"encoding/json"
	"testing"

	"tensors-router/internal/cluster"
	"tensors-router/internal/cook"
	"tensors-router/internal/hardware"
)

func TestValidateUnknownGPUCountWarnsWhenBackendKnownAndGPUCountUnknown(t *testing.T) {
	group := cookGroup{
		components: []cook.Component{{
			Kind:    cook.KindText,
			Source:  cook.SourceConfig,
			ModelID: "text-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "llama_sdcpp",
		hardware: hardware.Info{
			GPUBackend: hardware.GPUBackendVulkan,
			GPUCount:   0,
		},
		models: []cluster.Model{{
			LocalID: "text-model",
			Options: map[string]json.RawMessage{
				"usecuda": json.RawMessage("true"),
			},
		}},
	}

	issues := validateUnknownGPUCount(group, fact, nil)
	if len(issues) != 1 {
		t.Fatalf("expected one issue, got %d", len(issues))
	}
	if issues[0].Code != "gpu_count_unknown" {
		t.Fatalf("expected gpu_count_unknown, got %q", issues[0].Code)
	}
}

func TestValidateSeparateEmbeddingRuntimeRequiresModel(t *testing.T) {
	group := cookGroup{
		nodeID: "node-a",
		components: []cook.Component{{
			Kind:    cook.KindEmbeddings,
			Source:  cook.SourceConfig,
			ModelID: "embed-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "kobold",
		models: []cluster.Model{{
			LocalID: "embed-model",
			Options: map[string]json.RawMessage{
				"run_embed_separate": json.RawMessage("true"),
			},
		}},
	}
	issues := validateSeparateEmbeddingRuntime(group, fact, nil)
	if len(issues) != 1 || issues[0].Code != "separate_embeddings_model_required" {
		t.Fatalf("unexpected validation issues %#v", issues)
	}
	fact.models[0].Options["embeddingsmodel"] = json.RawMessage(`"embed.gguf"`)
	if issues := validateSeparateEmbeddingRuntime(group, fact, nil); len(issues) != 0 {
		t.Fatalf("valid separate embedding config was rejected %#v", issues)
	}
}

func TestValidateKoboldUnsupportedFieldsRejectsAgentFieldsOnlyForKobold(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText}}}
	for field, value := range map[string]string{"agent": "true", "agentload": `"session.json"`} {
		options := cook.Options{field: json.RawMessage(value)}
		issues := validateKoboldUnsupportedFields(group, cookNodeFacts{backendMode: "kobold"}, options)
		if len(issues) != 1 || issues[0].Code != "kobold_agent_unsupported" || issues[0].Field != field {
			t.Fatalf("%s: unexpected validation issues %#v", field, issues)
		}
		if issues := validateKoboldUnsupportedFields(group, cookNodeFacts{backendMode: "llama_sdcpp"}, options); len(issues) != 0 {
			t.Fatalf("%s: llama.cpp agent mode was rejected %#v", field, issues)
		}
	}
	if issues := validateKoboldUnsupportedFields(group, cookNodeFacts{backendMode: "kobold"}, cook.Options{"agent": json.RawMessage("false")}); len(issues) != 0 {
		t.Fatalf("disabled agent was rejected %#v", issues)
	}
}

func TestValidateUnknownGPUCountSkipsWhenBackendUnknown(t *testing.T) {
	group := cookGroup{
		components: []cook.Component{{
			Kind:    cook.KindText,
			Source:  cook.SourceConfig,
			ModelID: "text-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "kobold",
		hardware: hardware.Info{
			GPUBackend: hardware.GPUBackendUnknown,
			GPUCount:   0,
		},
		models: []cluster.Model{{
			LocalID: "text-model",
			Options: map[string]json.RawMessage{
				"usecuda": json.RawMessage("true"),
			},
		}},
	}

	issues := validateUnknownGPUCount(group, fact, nil)
	if len(issues) != 0 {
		t.Fatalf("expected no issues for unknown backend, got %d", len(issues))
	}
}

func TestValidateOptionSupportIncludesSourceConfigOptions(t *testing.T) {
	group := cookGroup{
		components: []cook.Component{{
			Kind:    cook.KindText,
			Source:  cook.SourceConfig,
			ModelID: "text-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "llama_sdcpp",
		hardware: hardware.Info{
			GPUBackend: hardware.GPUBackendVulkan,
			GPUCount:   1,
		},
		models: []cluster.Model{{
			LocalID: "text-model",
			Options: map[string]json.RawMessage{
				"unknown_flag": json.RawMessage("true"),
				"usecublas":    json.RawMessage("true"),
			},
		}},
	}

	issues := validateOptionSupport(group, fact, nil)
	if len(issues) != 1 {
		t.Fatalf("expected one issue, got %d", len(issues))
	}

	gotCodes := map[string]bool{}
	for _, issue := range issues {
		gotCodes[issue.Code] = true
	}
	if gotCodes["unverified_option"] {
		t.Fatal("unknown observed options should not emit unverified_option")
	}
	if !gotCodes["unsupported_option"] {
		t.Fatal("expected unsupported_option issue")
	}
}

func TestValidateOptionSupportCatalogsDocumentedBackendOptions(t *testing.T) {
	group := cookGroup{
		components: []cook.Component{{
			Kind:    cook.KindImage,
			Source:  cook.SourceConfig,
			ModelID: "image-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "kobold",
		hardware: hardware.Info{
			GPUBackend: hardware.GPUBackendCUDA,
			GPUCount:   1,
		},
		models: []cluster.Model{{
			LocalID: "image-model",
			Options: map[string]json.RawMessage{
				"baseconfig":      json.RawMessage(`"base.kcpps"`),
				"sdvaedevice":     json.RawMessage(`"main"`),
				"sdmaingpu":       json.RawMessage(`"0"`),
				"ttsmodel":        json.RawMessage(`"voice.gguf"`),
				"sampling_method": json.RawMessage(`"euler"`),
			},
		}},
	}

	issues := validateOptionSupport(group, fact, nil)
	for _, issue := range issues {
		if issue.Code == "unverified_option" {
			t.Fatalf("documented option emitted unverified warning: %#v", issue)
		}
	}
}

func TestValidateCUDAOptionsAllowsUseCUDAOnROCm(t *testing.T) {
	if cook.IsCUDAOnlyOption("usecuda") {
		t.Fatal("usecuda should not be limited to CUDA because ROCm uses the same field")
	}
	group := cookGroup{
		components: []cook.Component{{
			Kind:    cook.KindText,
			Source:  cook.SourceConfig,
			ModelID: "text-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "kobold",
		hardware: hardware.Info{
			GPUBackend: hardware.GPUBackendROCm,
			GPUCount:   1,
		},
		models: []cluster.Model{{
			LocalID: "text-model",
			Options: map[string]json.RawMessage{
				"usecuda": json.RawMessage("true"),
			},
		}},
	}

	issues := validateCUDAOptions(group, fact, nil)
	if len(issues) != 0 {
		t.Fatalf("expected no issue for usecuda on ROCm, got %#v", issues)
	}
}

func TestValidateThreadBudgetChecksThreadFieldsIndividually(t *testing.T) {
	group := cookGroup{
		components: []cook.Component{
			{
				Kind:    cook.KindText,
				Source:  cook.SourceConfig,
				ModelID: "text-model",
			},
			{
				Kind:    cook.KindImage,
				Source:  cook.SourceConfig,
				ImageID: "image-model",
			},
		},
	}
	fact := cookNodeFacts{
		backendMode: "kobold",
		hardware: hardware.Info{
			MaxThreads: 12,
			GPUBackend: hardware.GPUBackendCPU,
		},
		models: []cluster.Model{
			{
				LocalID: "text-model",
				Options: map[string]json.RawMessage{
					"threads":     json.RawMessage("8"),
					"blasthreads": json.RawMessage("8"),
				},
			},
			{
				ImageID: "image-model",
				Options: map[string]json.RawMessage{
					"sdthreads": json.RawMessage("8"),
				},
			},
		},
	}

	issues := validateThreadBudget(group, fact, nil)
	if len(issues) != 0 {
		t.Fatalf("expected separate thread fields to fit, got %#v", issues)
	}
}

func TestValidateThreadBudgetReportsOverflowField(t *testing.T) {
	group := cookGroup{
		components: []cook.Component{{
			Kind:    cook.KindText,
			Source:  cook.SourceConfig,
			ModelID: "text-model",
		}},
	}
	fact := cookNodeFacts{
		backendMode: "kobold",
		hardware: hardware.Info{
			MaxThreads: 12,
			GPUBackend: hardware.GPUBackendCPU,
		},
		models: []cluster.Model{{
			LocalID: "text-model",
			Options: map[string]json.RawMessage{
				"blasthreads": json.RawMessage("16"),
			},
		}},
	}

	issues := validateThreadBudget(group, fact, nil)
	if len(issues) != 1 {
		t.Fatalf("expected one issue, got %#v", issues)
	}
	if issues[0].Field != "blasthreads" {
		t.Fatalf("expected blasthreads field, got %q", issues[0].Field)
	}
}

func TestValidateKoboldUnsupportedFieldsRejectsExternalWorkers(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindText}}}
	for field, code := range map[string]string{"beavernetkey": "kobold_beavernet_unsupported", "hordekey": "kobold_horde_worker_unsupported"} {
		options := cook.Options{field: json.RawMessage(`"worker-key"`)}
		issues := validateKoboldUnsupportedFields(group, cookNodeFacts{backendMode: "kobold"}, options)
		if len(issues) != 1 || issues[0].Code != code || issues[0].Field != field || issues[0].Severity != "error" {
			t.Fatalf("%s: unexpected validation issues %#v", field, issues)
		}
		if issues := validateKoboldUnsupportedFields(group, cookNodeFacts{backendMode: "kobold"}, cook.Options{field: json.RawMessage(`""`)}); len(issues) != 0 {
			t.Fatalf("%s: an empty key was rejected %#v", field, issues)
		}
	}
}
