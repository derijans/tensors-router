package native

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tensors-router/internal/catalog"
	"tensors-router/internal/mcp"
)

func (manager *Manager) LaunchArguments(filename string) ([]string, error) {
	profile, err := manager.currentLaunchProfile()
	if err != nil {
		return nil, err
	}
	return manager.launchArgumentsFor(profile, filename)
}

func (manager *Manager) launchArgumentsFor(profile LaunchProfile, filename string) ([]string, error) {
	if filename != filepath.Base(filename) {
		return nil, fmt.Errorf("config filename %q is invalid", filename)
	}
	metadata, err := catalog.LoadRuntimeConfig(filepath.Join(manager.config.ConfigDir, filename))
	if err != nil {
		return nil, err
	}
	host, port := manager.endpoint.HostPort()
	mcpServersPath := ""
	if manager.config.MCP != nil {
		result, err := manager.config.MCP.Reconcile(filename, mcp.BackendLlama)
		if err != nil {
			return nil, err
		}
		mcpServersPath = result.ServersPath
	}
	args, err := manager.argumentBuilder(metadata, launchTarget{
		modelID:        strings.TrimSuffix(filename, filepath.Ext(filename)),
		host:           host,
		port:           port,
		mcpServersPath: mcpServersPath,
		videoFFmpegDir: manager.config.VideoFFmpegDir,
	})
	if err != nil {
		return nil, err
	}
	args = append(args, manager.extraArgsFilter(metadata, profile.ExtraArgs)...)
	return args, nil
}

func launchCommand(profile LaunchProfile, args []string) *exec.Cmd {
	cmd := exec.Command(profile.BinaryPath, args...)
	cmd.Env = ProcessEnv(profile.BinaryPath, os.Environ())
	return cmd
}
