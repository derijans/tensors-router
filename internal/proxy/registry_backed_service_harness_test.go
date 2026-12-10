package proxy

import (
	"context"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
	"tensors-router/internal/modelstate"
)

const registryBackedNodeID = "registry-node"

type registryBackedServiceSettings struct {
	separatePool    bool
	modelStateStore *modelstate.Store
	requestProfiles *catalog.RequestProfilePolicy
}

type registryBackedServiceOption func(*registryBackedServiceSettings)

func withSeparatePool() registryBackedServiceOption {
	return func(settings *registryBackedServiceSettings) { settings.separatePool = true }
}

func withModelState(store *modelstate.Store) registryBackedServiceOption {
	return func(settings *registryBackedServiceSettings) { settings.modelStateStore = store }
}

func withRequestProfiles(policy catalog.RequestProfilePolicy) registryBackedServiceOption {
	return func(settings *registryBackedServiceSettings) { settings.requestProfiles = &policy }
}

type registryBackedDecisionNode struct {
	service  *Service
	registry *cluster.Registry
	text     *healthProbeBlockingBackend
	separate *fakeBackend
	requests *recordedLlamaRequests
}

func newRegistryBackedServiceConfig(t *testing.T, configs map[string]string, backendMode string) ServiceConfig {
	t.Helper()
	configDir := t.TempDir()
	for modelID, content := range configs {
		if err := os.WriteFile(filepath.Join(configDir, modelID+".kcpps"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	modelCatalog := catalog.New(configDir)
	models, err := modelCatalog.List()
	if err != nil {
		t.Fatal(err)
	}
	registry := cluster.NewRegistry(cluster.RoleStandalone, registryBackedNodeID, "")
	if err := registry.UpdateLocal(cluster.LocalModelsWithBackendMode(models, registryBackedNodeID, "", cluster.SourceLocal, backendMode)); err != nil {
		t.Fatal(err)
	}
	return ServiceConfig{
		BackendMode: backendMode,
		Catalog:     modelCatalog,
		ConfigDir:   configDir,
		Registry:    registry,
		ClusterRole: cluster.RoleStandalone,
		NodeID:      registryBackedNodeID,
		Logger:      log.New(io.Discard, "", 0),
	}
}

func startRegistryBackedService(t *testing.T, config ServiceConfig, separate Backend, options []registryBackedServiceOption) *Service {
	t.Helper()
	var settings registryBackedServiceSettings
	for _, option := range options {
		option(&settings)
	}
	config.ModelStateStore = settings.modelStateStore
	if settings.requestProfiles != nil {
		config.Catalog = catalog.NewWithRequestProfiles(config.ConfigDir, *settings.requestProfiles)
	}
	if settings.separatePool {
		if separate == nil {
			t.Fatal("this harness has no separate pool backend")
		}
		for mode, family := range config.BackendFamilies {
			family.SeparateBackend = func(string, SeparatePoolLane) (Backend, error) { return separate, nil }
			config.BackendFamilies[mode] = family
		}
	}
	service := NewService(config)
	t.Cleanup(func() { _ = service.Close(context.Background()) })
	return service
}

func newRegistryBackedDecisionService(t *testing.T, configs map[string]string, options ...registryBackedServiceOption) registryBackedDecisionNode {
	t.Helper()
	requests := &recordedLlamaRequests{}
	textServer := httptest.NewServer(requests.handler(t))
	t.Cleanup(textServer.Close)
	imageServer := httptest.NewServer(readyImageHandler(t))
	t.Cleanup(imageServer.Close)
	node := registryBackedDecisionNode{
		text:     &healthProbeBlockingBackend{fakeBackend: &fakeBackend{url: mustParseURL(t, textServer.URL), healthy: true}},
		separate: &fakeBackend{url: mustParseURL(t, textServer.URL), healthy: true},
		requests: requests,
	}
	config := newRegistryBackedServiceConfig(t, configs, BackendModeLlamaSDCPP)
	config.BackendFamilies = map[string]BackendFamilyConfig{
		BackendModeLlamaSDCPP: {TextBackend: node.text, ImageBackend: &fakeBackend{url: mustParseURL(t, imageServer.URL), healthy: true}},
	}
	node.registry = config.Registry
	node.service = startRegistryBackedService(t, config, node.separate, options)
	return node
}

func newRegistryBackedVLLMDecisionService(t *testing.T, configs map[string]string, options ...registryBackedServiceOption) (*Service, vllmDecisionRuntimes) {
	t.Helper()
	runtimes := vllmDecisionRuntimes{text: &vllmRuntimeRecorder{}, embeddings: &vllmRuntimeRecorder{}}
	textBackend := newVLLMRuntimeBackend(t, runtimes.text)
	config := newRegistryBackedServiceConfig(t, configs, BackendModeVLLM)
	config.BackendFamilies = map[string]BackendFamilyConfig{
		BackendModeVLLM: {TextBackend: textBackend, EmbeddingsBackend: newVLLMRuntimeBackend(t, runtimes.embeddings), TranscriptionBackend: textBackend},
	}
	return startRegistryBackedService(t, config, nil, options), runtimes
}
