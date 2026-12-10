package proxy

import (
	"path/filepath"
	"testing"

	"tensors-router/internal/catalog"
)

func TestCookWarnsDecisionDefaultWithoutDecisionModel(t *testing.T) {
	configDir := packageTempDir(t)
	root := packageTempDir(t)
	textPath := writeCookModelFile(t, root, "text.gguf")
	writeDecisionGGUF(t, filepath.Join(root, "clef.gguf"), "clef")
	writeProxyTestConfig(t, configDir, "text-marked", `{"backend_mode":"llama_sdcpp","model_param":"`+textPath+`","router_decision_default":true}`)
	service := newKoboldCookTestService(t, configDir, root)

	text := `{"kind":"text","source":"file","file_path":"` + textPath + `"}`
	decision := `{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "clef.gguf")) + `"}`
	cases := []struct {
		name       string
		body       string
		wantWarned bool
	}{
		{"llama text marked", cookRequest(`"backend_mode":"llama_sdcpp","router_decision_default":true`, text), true},
		{"source config marked", cookRequest(`"contextsize":4096`, `{"kind":"text","source":"config","model_id":"text-marked"}`), true},
		{"llama decision model with decision type none", cookRequest(`"backend_mode":"llama_sdcpp","decision_type":"none","router_decision_default":true`, decision), true},
		{"llama text not marked", cookRequest(`"backend_mode":"llama_sdcpp","router_decision_default":false`, text), false},
		{"llama explicit decision type", cookRequest(`"backend_mode":"llama_sdcpp","decision_type":"clef","router_decision_default":true`, text), false},
	}
	for _, testCase := range cases {
		issues := previewCookIssues(t, service, testCase.body)
		issue, warned := issues["decision_default_without_decision_model"]
		if warned != testCase.wantWarned || (warned && (issue.Severity != "warning" || issue.Field != catalog.DecisionDefaultKey || issue.NodeID != "node-a")) {
			t.Fatalf("%s: issues=%#v, want decision_default_without_decision_model warned=%t", testCase.name, issues, testCase.wantWarned)
		}
	}
}

func TestCookAcceptsDecisionDefaultOnDecisionModel(t *testing.T) {
	configDir := packageTempDir(t)
	root := packageTempDir(t)
	writeDecisionGGUF(t, filepath.Join(root, "clef.gguf"), "clef")
	service := newKoboldCookTestService(t, configDir, root)
	decision := `{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "clef.gguf")) + `"}`

	issues := previewCookIssues(t, service, cookRequest(`"backend_mode":"llama_sdcpp","router_decision_default":true`, decision))
	if len(issues) != 0 {
		t.Fatalf("marked llama.cpp decision model, got issues %#v", issues)
	}
}
