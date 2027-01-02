package proxy

import (
	"tensors-router/internal/backendmode"
	"tensors-router/internal/cook"
	"tensors-router/internal/mcp"
	"tensors-router/internal/vllm"
)

func validateConfigFile(content []byte, options cook.Options, defaultBackendMode string) error {
	if err := mcp.Validate(content, defaultBackendMode); err != nil {
		return err
	}
	configuredMode, _, err := cook.BackendModeOption(options)
	if err != nil {
		return err
	}
	mode, err := backendmode.Resolve(configuredMode, defaultBackendMode)
	if err != nil || mode != backendmode.VLLM {
		return err
	}
	_, err = vllm.ParseModelConfig(content)
	return err
}
