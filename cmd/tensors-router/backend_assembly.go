package main

import (
	"context"
	"fmt"
	"path/filepath"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
	"tensors-router/internal/kobold"
	"tensors-router/internal/mcp"
	"tensors-router/internal/native"
	"tensors-router/internal/proxy"
)

const dynamicLoopbackURL = "http://127.0.0.1:0"

type backendAssembly struct {
	cfg            config.Config
	profiles       launchProfiles
	mcpReconciler  *mcp.Reconciler
	videoFFmpegDir string
}

func (assembly backendAssembly) create() (map[string]proxy.BackendFamilyConfig, []func(context.Context) error, error) {
	koboldManager, err := kobold.NewManager(assembly.koboldProcess())
	if err != nil {
		return nil, nil, err
	}
	llamaManager, err := native.NewLlamaManager(assembly.llamaProcess())
	if err != nil {
		return nil, nil, err
	}
	sdcppManager, err := native.NewSDCPPManager(assembly.sdcppProcess())
	if err != nil {
		return nil, nil, err
	}
	whisperCPPManager, err := native.NewWhisperCPPManager(assembly.whisperCPPProcess())
	if err != nil {
		return nil, nil, err
	}

	families := map[string]proxy.BackendFamilyConfig{
		proxy.BackendModeKobold: {
			TextBackend:     koboldManager,
			ImageBackend:    koboldManager,
			SeparateBackend: assembly.separateKobold,
			Start:           koboldManager.Start,
			Stop:            stopKoboldManagers(koboldManager),
			StopPrimary:     koboldManager.Stop,
		},
		proxy.BackendModeLlamaSDCPP: {
			TextBackend:          llamaManager,
			ImageBackend:         sdcppManager,
			TranscriptionBackend: whisperCPPManager,
			SeparateBackend:      assembly.separateLlama,
			Stop:                 stopNativeManagers(llamaManager, sdcppManager, whisperCPPManager),
			StopPrimary:          stopNativeManagers(llamaManager, sdcppManager, whisperCPPManager),
		},
	}
	shutdownBackends := []func(context.Context) error{
		stopKoboldManagers(koboldManager),
		stopNativeManagers(llamaManager, sdcppManager, whisperCPPManager),
		releaseKoboldEndpoints(koboldManager),
		releaseNativeEndpoints(llamaManager, sdcppManager, whisperCPPManager),
	}
	return families, shutdownBackends, nil
}

func (assembly backendAssembly) separateKobold(name string, lane proxy.SeparatePoolLane) (proxy.Backend, error) {
	processConfig := assembly.koboldProcess()
	processConfig.BackendURL = dynamicLoopbackURL
	processConfig.DataDir = filepath.Join(assembly.cfg.Kobold.DataDir, "separate", name)
	processConfig.MCP = nil
	switch lane {
	case proxy.SeparatePoolEmbeddingsComponent:
		return kobold.NewEmbeddingsManager(processConfig)
	case proxy.SeparatePoolWholeConfig:
		return kobold.NewManager(processConfig)
	default:
		return nil, unsupportedSeparateLane(lane, proxy.BackendModeKobold)
	}
}

func (assembly backendAssembly) separateLlama(name string, lane proxy.SeparatePoolLane) (proxy.Backend, error) {
	processConfig := assembly.llamaProcess()
	processConfig.BackendURL = dynamicLoopbackURL
	processConfig.DataDir = filepath.Join(assembly.cfg.Llama.DataDir, "separate", name)
	processConfig.MCP = nil
	switch lane {
	case proxy.SeparatePoolEmbeddingsComponent:
		return native.NewLlamaEmbeddingsManager(processConfig)
	case proxy.SeparatePoolWholeConfig:
		return native.NewLlamaManager(processConfig)
	default:
		return nil, unsupportedSeparateLane(lane, proxy.BackendModeLlamaSDCPP)
	}
}

func unsupportedSeparateLane(lane proxy.SeparatePoolLane, mode string) error {
	return fmt.Errorf("separate runtime lane %q is not supported by %s", lane, mode)
}

func (assembly backendAssembly) koboldProcess() kobold.ProcessConfig {
	return kobold.ProcessConfig{
		BackendURL:      assembly.cfg.Kobold.BackendURL,
		ConfigDir:       assembly.cfg.Models.ConfigDir,
		DataDir:         assembly.cfg.Kobold.DataDir,
		LaunchProfiles:  assembly.profiles.kobold(),
		Logging:         assembly.cfg.Logging.BackendLogsToDisk,
		MCP:             assembly.mcpReconciler,
		RequestProfiles: requestProfilePolicy(assembly.cfg),
	}
}

func (assembly backendAssembly) llamaProcess() native.ProcessConfig {
	process := assembly.nativeProcess(backendkind.LlamaServer, func(cfg config.Config) config.NativeServerConfig { return cfg.Llama })
	process.MCP = assembly.mcpReconciler
	process.VideoFFmpegDir = assembly.videoFFmpegDir
	return process
}

func (assembly backendAssembly) sdcppProcess() native.ProcessConfig {
	return assembly.nativeProcess(backendkind.SDServer, func(cfg config.Config) config.NativeServerConfig { return cfg.SDCPP })
}

func (assembly backendAssembly) whisperCPPProcess() native.ProcessConfig {
	return assembly.nativeProcess(backendkind.WhisperServer, func(cfg config.Config) config.NativeServerConfig { return cfg.WhisperCPP })
}

func (assembly backendAssembly) nativeProcess(backendID string, section func(config.Config) config.NativeServerConfig) native.ProcessConfig {
	server := section(assembly.cfg)
	return native.ProcessConfig{
		BackendURL:     server.BackendURL,
		ConfigDir:      assembly.cfg.Models.ConfigDir,
		DataDir:        server.DataDir,
		LaunchProfiles: assembly.profiles.native(backendID, section),
		Logging:        assembly.cfg.Logging.BackendLogsToDisk,
	}
}
