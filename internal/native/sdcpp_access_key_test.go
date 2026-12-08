package native

import (
	"context"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestSDCPPLaunchProtectsServerWithPerLaunchAPIKey(t *testing.T) {
	manager, dataDir := newFakeSDCPPManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	finishCapture := manager.BeginLoadCapture(1 << 20)
	if err := manager.ReloadConfig(ctx, "image.kcpps"); err != nil {
		t.Fatal(err)
	}
	keyPath, key := singleAccessKeyFile(t, dataDir)
	if decoded, err := hex.DecodeString(key); err != nil || len(decoded) != 32 {
		t.Fatalf("key file holds %q, want 32 random bytes in hex", key)
	}
	assertOwnerOnlyFile(t, keyPath)
	if status := statusOf(t, http.DefaultClient, manager); status != http.StatusUnauthorized {
		t.Fatalf("request without the router key got %d, want 401", status)
	}
	if status := statusOf(t, manager.HTTPClient(), manager); status != http.StatusOK {
		t.Fatalf("request through the router client got %d, want 200", status)
	}
	secrets := finishCapture().Secrets
	if !slices.Contains(secrets, key) || !slices.Contains(secrets, keyPath) {
		t.Fatalf("load capture secrets %v do not redact the key and its file", secrets)
	}
	if err := manager.Unload(ctx); err != nil {
		t.Fatal(err)
	}
	if remaining := accessKeyFiles(t, dataDir); len(remaining) != 0 {
		t.Fatalf("key files %v survived the stopped sd-server", remaining)
	}
}

func TestSDCPPRejectsRouterOwnedAPIKeyArguments(t *testing.T) {
	for _, extra := range [][]string{{"--api-key", "client-key"}, {"--api-key-file", "client.key"}} {
		_, err := NewSDCPPManager(ProcessConfig{BackendURL: "http://127.0.0.1:7860", BinaryPath: "sd-server", ExtraArgs: extra})
		if err == nil {
			t.Fatalf("extra args %v were accepted, but the router owns the sd-server API key", extra)
		}
	}
}

func newFakeSDCPPManager(t *testing.T) (*Manager, string) {
	t.Helper()
	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, "image.kcpps"), []byte(`{"sdmodel":"C:/missing/image.safetensors"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(t.TempDir(), "sdcpp")
	manager, err := NewSDCPPManager(ProcessConfig{
		BackendURL: "http://127.0.0.1:" + freeTCPPort(t),
		BinaryPath: buildFakeNativeServer(t),
		ConfigDir:  configDir,
		DataDir:    dataDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	return manager, dataDir
}

func accessKeyFiles(t *testing.T, dataDir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dataDir, sdServerAPIKeyFilePattern))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func singleAccessKeyFile(t *testing.T, dataDir string) (string, string) {
	t.Helper()
	files := accessKeyFiles(t, dataDir)
	if len(files) != 1 {
		t.Fatalf("found key files %v, want exactly one per launch", files)
	}
	content, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	return files[0], string(content)
}

func assertOwnerOnlyFile(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("key file mode %o, want 0600", mode)
	}
}

func statusOf(t *testing.T, client *http.Client, manager *Manager) int {
	t.Helper()
	target := manager.URL()
	target.Path = "/sdapi/v1/sd-models"
	response, err := client.Get(target.String())
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}
