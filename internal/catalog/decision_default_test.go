package catalog

import "testing"

func TestConfigHashIgnoresDecisionDefaultMarker(t *testing.T) {
	unmarked := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","contextsize":4096}`
	marked := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","contextsize":4096,"router_decision_default":true}`

	if ConfigHash([]byte(marked)) != ConfigHash([]byte(unmarked)) {
		t.Fatal("router_decision_default changed the config hash")
	}
}

func TestConfigHashKeepsOtherRouterKeys(t *testing.T) {
	plain := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf"}`
	withUnloadPolicy := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","router_unload_policy":"never"}`

	if ConfigHash([]byte(withUnloadPolicy)) == ConfigHash([]byte(plain)) {
		t.Fatal("router_unload_policy no longer changes the config hash")
	}
}

func TestConfigHashKeepsNestedDecisionDefaultKey(t *testing.T) {
	plain := `{"backend_mode":"vllm","vllm":{"task":"generate"}}`
	nested := `{"backend_mode":"vllm","vllm":{"task":"generate","router_decision_default":true}}`

	if ConfigHash([]byte(nested)) == ConfigHash([]byte(plain)) {
		t.Fatal("a nested router_decision_default key was dropped from the config hash")
	}
}

func TestCatalogReadsDecisionDefaultMarker(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		settings   map[string]any
		wantMarked bool
		wantFailed bool
	}{
		{name: "boolean true", settings: map[string]any{DecisionDefaultKey: true}, wantMarked: true},
		{name: "legacy on", settings: map[string]any{DecisionDefaultKey: "on"}, wantMarked: true},
		{name: "boolean false", settings: map[string]any{DecisionDefaultKey: false}},
		{name: "absent", settings: nil},
		{name: "invalid value", settings: map[string]any{DecisionDefaultKey: "maybe"}, wantFailed: true},
		{name: "foreign case", settings: map[string]any{"Router_Decision_Default": true}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			model := newDecisionFixture(t, "clef", testCase.settings).model()

			if model.DecisionDefault != testCase.wantMarked {
				t.Fatalf("DecisionDefault=%t, want %t", model.DecisionDefault, testCase.wantMarked)
			}
			if failed := model.AssetState == "failed"; failed != testCase.wantFailed {
				t.Fatalf("AssetState=%q AssetFailure=%q, want failed=%t", model.AssetState, model.AssetFailure, testCase.wantFailed)
			}
			if testCase.wantFailed && model.AssetFailure != "router_decision_default must be true or false" {
				t.Fatalf("AssetFailure=%q", model.AssetFailure)
			}
		})
	}
}

func TestForeignCaseDecisionDefaultKeyStillCountsInConfigHash(t *testing.T) {
	plain := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf"}`
	foreignCase := `{"backend_mode":"llama_sdcpp","model_param":"d1.gguf","Router_Decision_Default":true}`

	if ConfigHash([]byte(foreignCase)) == ConfigHash([]byte(plain)) {
		t.Fatal("a foreign-case Router_Decision_Default key was dropped from the config hash")
	}
}
