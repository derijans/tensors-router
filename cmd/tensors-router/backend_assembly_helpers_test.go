package main

import (
	"context"

	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/config"
	"tensors-router/internal/kobold"
	"tensors-router/internal/mcp"
	"tensors-router/internal/native"
	"tensors-router/internal/proxy"
)

func fixedBackendAssembly(cfg config.Config) backendAssembly {
	startSettings := func() config.Config { return cfg }
	return backendAssembly{cfg: cfg, profiles: launchProfiles{startSettings: startSettings, installations: backendmanagement.ConfiguredSelections(cfg)}}
}

func createBackends(cfg config.Config, mcpReconciler *mcp.Reconciler, videoFFmpegDir string) (map[string]proxy.BackendFamilyConfig, []func(context.Context) error, error) {
	assembly := fixedBackendAssembly(cfg)
	assembly.mcpReconciler = mcpReconciler
	assembly.videoFFmpegDir = videoFFmpegDir
	return assembly.create()
}

func koboldSeparateBackend(cfg config.Config) func(string, proxy.SeparatePoolLane) (proxy.Backend, error) {
	return fixedBackendAssembly(cfg).separateKobold
}

func llamaSeparateBackend(cfg config.Config, videoFFmpegDir string) func(string, proxy.SeparatePoolLane) (proxy.Backend, error) {
	assembly := fixedBackendAssembly(cfg)
	assembly.videoFFmpegDir = videoFFmpegDir
	return assembly.separateLlama
}

func koboldProcessConfig(cfg config.Config) kobold.ProcessConfig {
	return fixedBackendAssembly(cfg).koboldProcess()
}

func llamaProcessConfig(cfg config.Config) native.ProcessConfig {
	return fixedBackendAssembly(cfg).llamaProcess()
}

func sdcppProcessConfig(cfg config.Config) native.ProcessConfig {
	return fixedBackendAssembly(cfg).sdcppProcess()
}
