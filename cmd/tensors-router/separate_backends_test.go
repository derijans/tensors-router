package main

import (
	"strings"
	"testing"

	"tensors-router/internal/config"
	"tensors-router/internal/proxy"
)

type endpointReleaser interface {
	ReleaseEndpoint()
}

func separateBackendTestConfig(t *testing.T) config.Config {
	t.Helper()
	var cfg config.Config
	cfg.Kobold.DataDir = t.TempDir()
	cfg.Llama.DataDir = t.TempDir()
	return cfg
}

func separateBackendFactories(t *testing.T) map[string]func(string, proxy.SeparatePoolLane) (proxy.Backend, error) {
	cfg := separateBackendTestConfig(t)
	return map[string]func(string, proxy.SeparatePoolLane) (proxy.Backend, error){
		proxy.BackendModeKobold:     koboldSeparateBackend(cfg),
		proxy.BackendModeLlamaSDCPP: llamaSeparateBackend(cfg, ""),
	}
}

func TestLlamaSeparateBackendRejectsUnknownLane(t *testing.T) {
	for mode, factory := range separateBackendFactories(t) {
		backend, err := factory("entry", proxy.SeparatePoolLane("image"))
		if err == nil {
			if releaser, ok := backend.(endpointReleaser); ok {
				releaser.ReleaseEndpoint()
			}
			t.Fatalf("%s built a backend for an unsupported separate lane", mode)
		}
		if want := `separate runtime lane "image" is not supported by ` + mode; !strings.Contains(err.Error(), want) {
			t.Fatalf("%s error %q does not name the rejected lane, want %q", mode, err, want)
		}
	}
}

func TestSeparateBackendsBuildBothPoolLanes(t *testing.T) {
	for mode, factory := range separateBackendFactories(t) {
		for _, lane := range []proxy.SeparatePoolLane{proxy.SeparatePoolWholeConfig, proxy.SeparatePoolEmbeddingsComponent} {
			backend, err := factory("entry", lane)
			if err != nil {
				t.Fatalf("%s lane %s: %v", mode, lane, err)
			}
			if releaser, ok := backend.(endpointReleaser); ok {
				releaser.ReleaseEndpoint()
			}
		}
	}
}
