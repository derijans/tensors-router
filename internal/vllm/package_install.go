package vllm

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	pythonRuntimesDirectoryName = "python"
	bootstrapDirectoryName      = "bootstrap"
	packageDownloadTimeout      = "300"
)

func (installer UVEnvironmentInstaller) installPackages(ctx context.Context, profile Profile, environmentPath string, phase func(string) error) error {
	if profile.packages == nil {
		return fmt.Errorf("vLLM profile %q names no packages to install", profile.ID)
	}
	workspace, err := installer.packageWorkspace(environmentPath)
	if err != nil {
		return err
	}
	uvPath, err := stageRequiredUV(environmentPath)
	if err != nil {
		return err
	}
	steps := installationSteps{runner: installer.Runner, logs: installer.Logs, environment: workspace.variables(), directory: environmentPath}
	if err := phase("creating_environment"); err != nil {
		return err
	}
	if err := steps.run(ctx, "create isolated Python environment", uvPath, packageEnvironmentArguments(profile, environmentPath)); err != nil {
		return err
	}
	if err := phase("installing_packages"); err != nil {
		return err
	}
	return steps.run(ctx, "install unverified vLLM packages", uvPath, packageInstallArguments(profile, environmentPath))
}

func (installer UVEnvironmentInstaller) packageWorkspace(environmentPath string) (packageWorkspace, error) {
	if installer.DataDir == "" {
		return packageWorkspace{}, fmt.Errorf("package installs require the companion data directory")
	}
	dataDir, err := filepath.Abs(installer.DataDir)
	if err != nil {
		return packageWorkspace{}, err
	}
	workspace := packageWorkspace{environment: environmentPath, pythonRuntimes: filepath.Join(dataDir, pythonRuntimesDirectoryName)}
	return workspace, workspace.prepare()
}

func stageRequiredUV(environmentPath string) (string, error) {
	if err := ensurePrivateDirectory(filepath.Join(environmentPath, bootstrapDirectoryName)); err != nil {
		return "", err
	}
	uvPath := stagedUVPath(environmentPath)
	embedded, err := stageEmbeddedUV(uvPath)
	if err != nil {
		return "", fmt.Errorf("stage embedded uv bootstrap: %w", err)
	}
	if !embedded {
		return "", fmt.Errorf("companion has no embedded uv bootstrap; unverified installs require a build with the embedded uv bootstrap")
	}
	return uvPath, makeExecutable(uvPath)
}

func stagedUVPath(environmentPath string) string {
	uvPath := filepath.Join(environmentPath, bootstrapDirectoryName, "uv")
	if runtime.GOOS == "windows" {
		uvPath += ".exe"
	}
	return uvPath
}

func packageEnvironmentArguments(profile Profile, environmentPath string) []string {
	return []string{"venv", pythonFlag, profile.PythonVersion, "--managed-python", "--relocatable", "--no-project", "--allow-existing", environmentPath}
}

func packageInstallArguments(profile Profile, environmentPath string) []string {
	packages := profile.packages
	arguments := []string{"pip", "install", pythonFlag, environmentPythonPath(environmentPath), "--only-binary", "vllm"}
	arguments = appendStringFlag(arguments, "--index-url", packages.IndexURL)
	arguments = appendStringFlag(arguments, "--extra-index-url", packages.ExtraIndexURL)
	arguments = appendStringFlag(arguments, "--torch-backend", packages.TorchBackend)
	return append(arguments, packages.Requirement)
}

type packageWorkspace struct {
	environment    string
	pythonRuntimes string
}

func (workspace packageWorkspace) cache() string {
	return filepath.Join(filepath.Dir(workspace.environment), "uv-cache")
}

func (workspace packageWorkspace) temporary() string {
	return filepath.Join(filepath.Dir(workspace.environment), "tmp")
}

func (workspace packageWorkspace) prepare() error {
	for _, directory := range []string{workspace.pythonRuntimes, workspace.cache(), workspace.temporary()} {
		if err := ensurePrivateDirectory(directory); err != nil {
			return err
		}
	}
	return nil
}

func (workspace packageWorkspace) variables() []string {
	variables := []string{
		"HOME=" + workspace.environment,
		"TMPDIR=" + workspace.temporary(),
		"UV_CACHE_DIR=" + workspace.cache(),
		"UV_PYTHON_INSTALL_DIR=" + workspace.pythonRuntimes,
		"UV_HTTP_TIMEOUT=" + packageDownloadTimeout,
		"UV_NO_CONFIG=1",
		"PYTHONNOUSERSITE=1",
		"PYTHONDONTWRITEBYTECODE=1",
		"PIP_CONFIG_FILE=" + os.DevNull,
		"PIP_DISABLE_PIP_VERSION_CHECK=1",
	}
	if path := os.Getenv("PATH"); path != "" && !strings.ContainsAny(path, "\x00\r\n") {
		variables = append(variables, "PATH="+path)
	}
	return variables
}

type installationSteps struct {
	runner      CommandRunner
	logs        io.Writer
	environment []string
	directory   string
}

func (steps installationSteps) run(ctx context.Context, action string, executable string, arguments []string) error {
	_, err := steps.output(ctx, action, executable, arguments)
	return err
}

func (steps installationSteps) output(ctx context.Context, action string, executable string, arguments []string) (string, error) {
	runner := steps.runner
	if runner == nil {
		runner = ExecCommandRunner{}
	}
	logs := steps.logs
	if logs == nil {
		logs = io.Discard
	}
	captured := newBoundedLog(maximumRuntimeLogBytes)
	if err := runner.Run(ctx, executable, arguments, steps.environment, steps.directory, io.MultiWriter(logs, captured)); err != nil {
		if details := captured.String(); details != "" {
			return "", fmt.Errorf("%s: %w: %s", action, err, details)
		}
		return "", fmt.Errorf("%s: %w", action, err)
	}
	return captured.String(), nil
}
