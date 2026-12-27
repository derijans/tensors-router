package config

import (
	"fmt"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/backendwrapper"
)

func (cfg Config) CheckFileBackends() error {
	return validateFileBackends(&cfg)
}

func (cfg Config) CheckManagedBackends() error {
	return runChecks(&cfg,
		validateManagementDir,
		validateBackendMode,
		validateKoboldEndpoints,
		validateBackendEndpointUniqueness,
		validateKoboldProcess,
		validateNativeServers,
		validateWrapperPaths,
	)
}

func validateFileBackends(cfg *Config) error {
	return runChecks(cfg,
		validateBackendMode,
		validateKoboldEndpoints,
		validateBackendEndpointUniqueness,
		validateKoboldBinary,
		validateKoboldProcess,
		validateServersOfSplitMode,
		validateWrapperPaths,
		validateUpdates,
	)
}

func validateBackendMode(cfg *Config) error {
	if !backendmode.Valid(cfg.Backend.Mode) {
		return fmt.Errorf("backend.mode must be kobold, llama_sdcpp, or vllm")
	}
	return nil
}

func validateWrapperPaths(cfg *Config) error {
	for _, server := range []struct{ section, wrapperPath string }{
		{"kobold", cfg.Kobold.WrapperPath},
		{"llama", cfg.Llama.WrapperPath},
		{"sdcpp", cfg.SDCPP.WrapperPath},
		{"whispercpp", cfg.WhisperCPP.WrapperPath},
	} {
		if err := backendwrapper.CheckPath(server.wrapperPath); err != nil {
			return fmt.Errorf("%s.wrapper_path %w", server.section, err)
		}
	}
	return nil
}

func validateServersOfSplitMode(cfg *Config) error {
	if cfg.Backend.Mode != backendmode.LlamaSDCPP {
		return nil
	}
	return runChecks(cfg, validateNativeServers, validateNativeBinaries)
}

func validateKoboldBinary(cfg *Config) error {
	return requireBinaryPath("kobold", cfg.Kobold.BinaryPath)
}

func validateNativeBinaries(cfg *Config) error {
	if err := requireBinaryPath("llama", cfg.Llama.BinaryPath); err != nil {
		return err
	}
	if err := requireBinaryPath("sdcpp", cfg.SDCPP.BinaryPath); err != nil {
		return err
	}
	return requireBinaryPath("whispercpp", cfg.WhisperCPP.BinaryPath)
}

func requireBinaryPath(section string, binaryPath string) error {
	if binaryPath == "" {
		return fmt.Errorf("%s.binary_path is required", section)
	}
	return nil
}
