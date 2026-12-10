package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/cook"
	"tensors-router/internal/siteapi"
)

func TestCookWarnsLegacyRunEmbedSeparate(t *testing.T) {
	configDir := packageTempDir(t)
	writeProxyTestConfig(t, configDir, "embed-legacy", `{"nomodel":true,"embeddingsmodel":"embed.gguf","run_embed_separate":true}`)
	writeProxyTestConfig(t, configDir, "embed-current", `{"nomodel":true,"embeddingsmodel":"embed.gguf","router_run_separate":true}`)
	service := newKoboldCookTestService(t, configDir, packageTempDir(t))

	legacy := previewCookIssues(t, service, `{"id":"made","components":[{"kind":"embeddings","source":"config","model_id":"embed-legacy"}]}`)
	if issue, ok := legacy["run_embed_separate_deprecated"]; !ok || issue.Severity != "warning" || issue.Field != "run_embed_separate" || issue.NodeID != "node-a" {
		t.Fatalf("legacy key: issues=%#v, want run_embed_separate_deprecated warning", legacy)
	}
	current := previewCookIssues(t, service, `{"id":"made","components":[{"kind":"embeddings","source":"config","model_id":"embed-current"}]}`)
	if _, ok := current["run_embed_separate_deprecated"]; ok {
		t.Fatalf("router_run_separate warned as deprecated: %#v", current)
	}
}

func TestCookWarnsRunSeparateWithoutSeparableCapability(t *testing.T) {
	configDir := packageTempDir(t)
	root := packageTempDir(t)
	textPath := writeCookModelFile(t, root, "text.gguf")
	embedPath := writeCookModelFile(t, root, "embed.gguf")
	writeDecisionGGUF(t, filepath.Join(root, "clef.gguf"), "clef")
	service := newKoboldCookTestService(t, configDir, root)

	text := `{"kind":"text","source":"file","file_path":"` + textPath + `"}`
	embeddings := `{"kind":"embeddings","source":"file","file_path":"` + embedPath + `"}`
	decision := `{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "clef.gguf")) + `"}`
	cases := []struct {
		name       string
		body       string
		wantWarned bool
	}{
		{"llama text only", cookRequest(`"backend_mode":"llama_sdcpp","router_run_separate":true`, text), true},
		{"kobold text only", cookRequest(`"router_run_separate":true`, text), true},
		{"llama text with embeddings", cookRequest(`"backend_mode":"llama_sdcpp","router_run_separate":true`, text, embeddings), false},
		{"llama decision model", cookRequest(`"backend_mode":"llama_sdcpp","router_run_separate":true`, decision), false},
		{"llama explicit decision type", cookRequest(`"backend_mode":"llama_sdcpp","decision_type":"clef","router_run_separate":true`, text), false},
		{"llama text not separate", cookRequest(`"backend_mode":"llama_sdcpp","router_run_separate":false`, text), false},
	}
	for _, testCase := range cases {
		issues := previewCookIssues(t, service, testCase.body)
		issue, warned := issues["run_separate_has_no_effect"]
		if warned != testCase.wantWarned || (warned && (issue.Severity != "warning" || issue.Field != "router_run_separate")) {
			t.Fatalf("%s: issues=%#v, want run_separate_has_no_effect warned=%t", testCase.name, issues, testCase.wantWarned)
		}
	}
}

func TestCookWarnsKoboldDecisionRunSeparate(t *testing.T) {
	configDir := packageTempDir(t)
	root := packageTempDir(t)
	writeDecisionGGUF(t, filepath.Join(root, "granite.gguf"), "granite-switch")
	service := newKoboldCookTestService(t, configDir, root)
	granite := `{"kind":"text","source":"file","file_path":"` + filepath.ToSlash(filepath.Join(root, "granite.gguf")) + `"}`

	kobold := previewCookIssues(t, service, cookRequest(`"router_run_separate":true`, granite))
	if issue, ok := kobold["run_separate_decision_ignored_on_kobold"]; !ok || issue.Severity != "warning" || issue.Field != "router_run_separate" {
		t.Fatalf("kobold decision: issues=%#v, want run_separate_decision_ignored_on_kobold warning", kobold)
	}
	if _, ok := kobold["run_separate_has_no_effect"]; ok {
		t.Fatalf("kobold decision warned twice: %#v", kobold)
	}
	llama := previewCookIssues(t, service, cookRequest(`"backend_mode":"llama_sdcpp","router_run_separate":true`, granite))
	if len(llama) != 0 {
		t.Fatalf("llama.cpp decision runs separately, got issues %#v", llama)
	}
}

func cookRequest(options string, components ...string) string {
	body := `{"id":"made","options":{` + options + `},"components":[`
	for index, component := range components {
		if index > 0 {
			body += ","
		}
		body += component
	}
	return body + `]}`
}

func writeCookModelFile(t *testing.T, root string, name string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(path)
}

func previewCookIssues(t *testing.T, service *Service, body string) map[string]cook.ValidationIssue {
	t.Helper()
	recorder := previewCook(service, body)
	return decodedCookIssues(t, recorder)
}

func decodedCookIssues(t *testing.T, recorder *httptest.ResponseRecorder) map[string]cook.ValidationIssue {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("cook preview status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response siteapi.CookResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("cook preview body %s: %v", recorder.Body.String(), err)
	}
	issues := make(map[string]cook.ValidationIssue, len(response.Validation))
	for _, issue := range response.Validation {
		issues[issue.Code] = issue
	}
	return issues
}
