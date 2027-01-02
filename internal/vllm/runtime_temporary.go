package vllm

import (
	"fmt"
	"os"
	"path/filepath"
)

func (manager *Manager) runtimeTemporaryDirectory() string {
	return filepath.Join(manager.dataDir, "tmp")
}

func (manager *Manager) clearRuntimeTemporaryDirectory() error {
	if err := os.RemoveAll(manager.runtimeTemporaryDirectory()); err != nil {
		return fmt.Errorf("clear temporary files of earlier vLLM runtimes: %w", err)
	}
	return ensurePrivateDirectory(manager.runtimeTemporaryDirectory())
}

func (manager *Manager) withRuntimeTemporaryDirectory(installMethod string, environment []string) []string {
	if installMethod == "oci" {
		return environment
	}
	return append(environment, "TMPDIR="+manager.runtimeTemporaryDirectory(), "VLLM_RPC_BASE_PATH="+os.TempDir())
}
