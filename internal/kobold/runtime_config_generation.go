package kobold

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tensors-router/internal/catalog"
)

var primaryOnlyEmbeddingKeys = []string{"embeddingsmodel", "embeddingsmaxctx", "embeddingsgpu", catalog.RunSeparateKey, catalog.LegacyRunEmbedSeparateKey}

var generationDefaultsKeys = []string{catalog.GenerationDefaultsKey, catalog.GenerationDefaultsOverwriteKey}

func (manager *Manager) runtimeConfig(filename string) (string, string, catalog.RuntimeConfig, error) {
	if filename == "" || filename != filepath.Base(filename) {
		return "", "", catalog.RuntimeConfig{}, fmt.Errorf("config filename %q is invalid", filename)
	}
	sourcePath := filepath.Join(manager.config.ConfigDir, filename)
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		if manager.role != embeddingsRole && os.IsNotExist(err) {
			return filename, "", catalog.RuntimeConfig{}, nil
		}
		return "", "", catalog.RuntimeConfig{}, err
	}
	metadata, err := catalog.LoadRuntimeConfig(sourcePath)
	if err != nil {
		return "", "", catalog.RuntimeConfig{}, err
	}
	if err := rejectKoboldUnsupportedFields(filename, content); err != nil {
		return "", "", catalog.RuntimeConfig{}, err
	}
	if !metadata.RunsSeparate() && manager.role == embeddingsRole {
		return "", "", catalog.RuntimeConfig{}, fmt.Errorf("config %q does not enable %s", filename, catalog.RunSeparateKey)
	}
	stripGenerationDefaults := manager.leavesGenerationDefaultsToRouter(content)
	if !metadata.RunsSeparate() && !stripGenerationDefaults {
		return filename, "", metadata, nil
	}
	generatedContent, err := manager.roleRuntimeContent(content, metadata, stripGenerationDefaults)
	if err != nil {
		return "", "", catalog.RuntimeConfig{}, err
	}
	runtimeDir := filepath.Join(manager.config.ConfigDir, routerRuntimeDirectory)
	if err := ensurePrivateRuntimeDir(runtimeDir); err != nil {
		return "", "", catalog.RuntimeConfig{}, err
	}
	runtimeName := manager.runtimeConfigName(filename, generatedContent)
	runtimePath := filepath.Join(runtimeDir, runtimeName)
	if err := materializeRuntimeConfig(runtimeDir, runtimePath, generatedContent); err != nil {
		return "", "", catalog.RuntimeConfig{}, err
	}
	manager.state.Lock()
	manager.generated[runtimePath] = struct{}{}
	manager.state.Unlock()
	return filepath.Join(routerRuntimeDirectory, runtimeName), runtimePath, metadata, nil
}

func rejectKoboldUnsupportedFields(filename string, content []byte) error {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(content, &values); err != nil {
		return err
	}
	found, ok := catalog.FirstKoboldUnsupportedField(values)
	if !ok {
		return nil
	}
	return fmt.Errorf("config %q sets %s: %s", filename, strings.Join(found.Field.Keys, " or "), found.Field.Reason)
}

func (manager *Manager) leavesGenerationDefaultsToRouter(content []byte) bool {
	return manager.role != embeddingsRole && manager.config.RequestProfiles.RouterOwnsGenerationDefaults(content)
}

func (manager *Manager) roleRuntimeContent(content []byte, metadata catalog.RuntimeConfig, stripGenerationDefaults bool) ([]byte, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(content, &values); err != nil {
		return nil, err
	}
	if manager.role == embeddingsRole {
		manager.state.Lock()
		if metadata.EmbeddingsGPU {
			manager.roleArgs = nil
		} else {
			manager.roleArgs = []string{"--usecpu"}
		}
		manager.state.Unlock()
		values = embeddingRuntimeValues(values, metadata.EmbeddingsGPU)
		return json.Marshal(values)
	}
	if metadata.RunsSeparate() {
		deleteKeys(values, primaryOnlyEmbeddingKeys)
	}
	if stripGenerationDefaults {
		deleteKeys(values, generationDefaultsKeys)
	}
	return json.Marshal(values)
}

func deleteKeys(values map[string]json.RawMessage, keys []string) {
	for valueKey := range values {
		if slices.ContainsFunc(keys, func(key string) bool { return strings.EqualFold(valueKey, key) }) {
			delete(values, valueKey)
		}
	}
}

func (manager *Manager) runtimeConfigName(filename string, generatedContent []byte) string {
	digest := sha256.Sum256(append([]byte(manager.role+"\x00"), generatedContent...))
	roleName := "primary"
	if manager.role == embeddingsRole {
		roleName = embeddingsRole
	}
	return fmt.Sprintf("%s-%s-%x.kcpps", safeRuntimeStem(filename), roleName, digest[:8])
}

func materializeRuntimeConfig(runtimeDir string, runtimePath string, generatedContent []byte) error {
	info, err := os.Lstat(runtimePath)
	if os.IsNotExist(err) {
		return writeRuntimeConfigAtomically(runtimeDir, runtimePath, generatedContent)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("generated runtime config %q is not a regular file", runtimePath)
	}
	existingContent, err := os.ReadFile(runtimePath)
	if err != nil {
		return err
	}
	if !bytes.Equal(existingContent, generatedContent) {
		return fmt.Errorf("generated runtime config %q has unexpected content", runtimePath)
	}
	return os.Chmod(runtimePath, 0o600)
}

func writeRuntimeConfigAtomically(runtimeDir string, runtimePath string, generatedContent []byte) error {
	temporary, err := os.CreateTemp(runtimeDir, ".runtime-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	writeErr := temporary.Chmod(0o600)
	if writeErr == nil {
		_, writeErr = temporary.Write(generatedContent)
	}
	if closeErr := temporary.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr == nil {
		writeErr = os.Rename(temporaryPath, runtimePath)
	}
	if writeErr != nil {
		_ = os.Remove(temporaryPath)
	}
	return writeErr
}
