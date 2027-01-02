package vllm

import (
	"context"
	"fmt"
	"log"
	"strconv"
)

const (
	ggufPluginPackage    = "vllm-gguf-plugin"
	ggufPluginVersion    = "0.0.5"
	ggufPluginEntryPoint = "gguf"

	ggufPluginRegistrationCheck = "import importlib.metadata as m; installed = m.version(%s); assert installed == %s, 'unexpected GGUF plugin ' + installed" +
		"; import vllm_gguf_plugin; vllm_gguf_plugin.register()"
)

func ggufPluginFor(vllmVersion string) string {
	if vllmVersion != SupportedVLLMVersion {
		return ""
	}
	return ggufPluginVersion
}

func (profile Profile) ggufPlugin() string {
	if !profile.installsPackages() {
		return ""
	}
	return profile.packages.GGUFPlugin
}

func (installer UVEnvironmentInstaller) InstallGGUFPlugin(ctx context.Context, profile Profile, environmentPath string) error {
	workspace, err := installer.packageWorkspace(environmentPath)
	if err != nil {
		return err
	}
	steps := installationSteps{runner: installer.Runner, logs: installer.Logs, environment: workspace.variables(), directory: environmentPath}
	if err := steps.run(ctx, "install the GGUF plugin", stagedUVPath(environmentPath), ggufPluginInstallArguments(profile, environmentPath)); err != nil {
		return err
	}
	steps.environment = packageRuntimeEnvironment(installMethodPackages, profile.ID, isolatedRuntimeEnvironment(environmentPath, ""))
	return steps.run(ctx, "register the GGUF plugin", environmentPythonPath(environmentPath), []string{"-I", "-c", ggufPluginCheck(profile.ggufPlugin())})
}

func ggufPluginInstallArguments(profile Profile, environmentPath string) []string {
	arguments := []string{"pip", "install", pythonFlag, environmentPythonPath(environmentPath), "--only-binary", ggufPluginPackage}
	arguments = appendStringFlag(arguments, "--index-url", profile.packages.IndexURL)
	return append(arguments, profile.packages.Requirement, ggufPluginPackage+"=="+profile.ggufPlugin())
}

func ggufPluginCheck(version string) string {
	return fmt.Sprintf(ggufPluginRegistrationCheck, strconv.Quote(ggufPluginPackage), strconv.Quote(version))
}

type ggufPluginState struct {
	Version string `json:"gguf_plugin_version,omitempty"`
	Error   string `json:"gguf_plugin_error,omitempty"`
}

func (manager *Manager) addGGUFPlugin(ctx context.Context, profile Profile, environmentPath string) ggufPluginState {
	if profile.ggufPlugin() == "" {
		return ggufPluginState{}
	}
	if err := manager.options.Installer.InstallGGUFPlugin(ctx, profile, environmentPath); err != nil {
		reason := errorText(sanitizeError(err))
		log.Printf("vLLM is installed without GGUF support: %s", reason)
		return ggufPluginState{Error: reason}
	}
	return ggufPluginState{Version: profile.ggufPlugin()}
}

func (plugin ggufPluginState) attempted() bool {
	return plugin != ggufPluginState{}
}

func (plugin ggufPluginState) environment(configuration VLLMModelConfig) []string {
	switch {
	case !plugin.attempted():
		return nil
	case configuration.GGUF == nil:
		return []string{"VLLM_PLUGINS="}
	default:
		return []string{"VLLM_PLUGINS=" + ggufPluginEntryPoint, "VLLM_RELOAD_MODE=layerwise"}
	}
}

func (plugin ggufPluginState) missingError() error {
	if plugin.Version != "" {
		return nil
	}
	if plugin.Error != "" {
		return fmt.Errorf("the installed vLLM cannot load GGUF files, because its GGUF plugin could not be added: %s", plugin.Error)
	}
	return fmt.Errorf("the installed vLLM cannot load GGUF files; that needs an NVIDIA GPU and vLLM %s for CUDA. If this is an older CUDA installation, install CUDA again with Change installation", SupportedVLLMVersion)
}
