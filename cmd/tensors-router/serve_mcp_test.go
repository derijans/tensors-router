package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/loaderrors"
)

func TestRouterStartsWithMCPAndConfigsThatCannotUseIt(t *testing.T) {
	site := newServeSite(t, fmt.Sprintf("mcp:\n  enabled: true\nauth:\n  admin_keys: [%q]\n", testAdminToken))
	configs := map[string]string{
		"vllm.kcpps":   `{"backend_mode":"vllm","vllm":{"snapshot":{"path":"/models/m","tree_digest":"` + strings.Repeat("a", 64) + `"}}}`,
		"legacy.kcpps": `{"backend_mode":"kobold","mcpfile":"legacy.json"}`,
	}
	for filename, content := range configs {
		if err := os.WriteFile(filepath.Join(site.directory, "kcpps", filename), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	runtime := site.startRouter(t)

	if models := runtime.registry.Models(); len(models) != len(configs) {
		t.Errorf("the router lists %d of %d models", len(models), len(configs))
	}
	recorded, err := runtime.stores.loadErrors.List(t.Context(), loaderrors.ListFilter{Phase: loaderrors.PhaseConfigParse})
	if err != nil {
		t.Fatal(err)
	}
	var faulty []string
	for _, record := range recorded.Records {
		if record.ConfigName != "" {
			faulty = append(faulty, record.ConfigName+": "+record.Message)
		}
	}
	if len(faulty) != 1 || !strings.HasPrefix(faulty[0], "legacy.kcpps: ") || !strings.Contains(faulty[0], "mcp_servers") {
		t.Errorf("recorded config faults = %q", faulty)
	}
}
