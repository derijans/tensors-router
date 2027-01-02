package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const vllmConfigWithoutMCP = `{"backend_mode":"vllm","vllm":{"snapshot":{"path":"/models/m"}}}`

func newEnabledReconciler(t *testing.T, configDir string) *Reconciler {
	t.Helper()
	reconciler, err := NewReconciler(Config{Enabled: true, Directory: filepath.Join(configDir, "artifacts"), ConfigDir: configDir})
	if err != nil {
		t.Fatal(err)
	}
	return reconciler
}

func TestVLLMConfigWithoutMCPIsValid(t *testing.T) {
	for name, test := range map[string]struct{ content, backend string }{
		"explicit mode": {vllmConfigWithoutMCP, BackendKobold},
		"global mode":   {`{"vllm":{}}`, BackendVLLM},
		"turned off":    {`{"backend_mode":"vllm","mcp_enabled":false,"mcp_servers":[{"name":"a","definition":{"command":"a"}}]}`, BackendKobold},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Validate([]byte(test.content), test.backend); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVLLMConfigWithMCPIsRefused(t *testing.T) {
	err := Validate([]byte(`{"backend_mode":"vllm","mcp_enabled":true}`), BackendKobold)
	if err == nil || !strings.Contains(err.Error(), "vLLM does not support MCP") {
		t.Fatalf("error = %v", err)
	}
}

func TestReconcileAllPreparesTheOtherConfigsWhenOneIsInvalid(t *testing.T) {
	configDir := t.TempDir()
	writeConfig(t, configDir, "a-broken.kcpps", `{"backend_mode":"kobold"`)
	writeConfig(t, configDir, "b-legacy.kcpps", `{"mcpfile":"legacy.json"}`)
	writeConfig(t, configDir, "c-vllm.kcpps", vllmConfigWithoutMCP)
	writeConfig(t, configDir, "d-tools.kcpps", `{"mcp_enabled":true,"mcp_servers":[{"name":"server","definition":{"command":"server"}}]}`)
	reconciler := newEnabledReconciler(t, configDir)

	invalid, err := reconciler.ReconcileAll(BackendLlama)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(invalid))
	for _, config := range invalid {
		names = append(names, config.Filename)
	}
	if got := strings.Join(names, " "); got != "a-broken.kcpps b-legacy.kcpps" {
		t.Errorf("reported configs = %q", got)
	}
	if _, err := os.Stat(filepath.Join(configDir, "artifacts", "d-tools", "servers.json")); err != nil {
		t.Errorf("the valid config behind the invalid ones was not prepared: %v", err)
	}
}

func TestReconcileAllStopsWhenTheArtifactDirectoryIsUnsafe(t *testing.T) {
	configDir := t.TempDir()
	writeConfig(t, configDir, "plain.kcpps", `{}`)
	reconciler := newEnabledReconciler(t, configDir)
	if err := os.Mkdir(filepath.Join(configDir, "artifacts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "artifacts", "plain"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := reconciler.ReconcileAll(BackendLlama); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("error = %v", err)
	}
}
