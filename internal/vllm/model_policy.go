package vllm

import "fmt"

type ModelPolicy struct {
	AllowTrustRemoteCode      bool
	AllowTrustRequestMMKwargs bool
	AllowExternalTools        bool
}

func (policy ModelPolicy) Check(configuration VLLMModelConfig) error {
	if configuration.TrustRemoteCode && !policy.AllowTrustRemoteCode {
		return fmt.Errorf("trust_remote_code requires explicit administrator configuration")
	}
	if configuration.TrustRequestMMKwargs && !policy.AllowTrustRequestMMKwargs {
		return fmt.Errorf("trust_request_mm_kwargs requires explicit administrator configuration")
	}
	if len(configuration.ExternalToolServers) > 0 && !policy.AllowExternalTools {
		return fmt.Errorf("external tool servers require explicit administrator configuration")
	}
	return nil
}

func (options ManagerOptions) modelPolicy() ModelPolicy {
	return ModelPolicy{
		AllowTrustRemoteCode:      options.AllowTrustRemoteCode,
		AllowTrustRequestMMKwargs: options.AllowTrustRequestMMKwargs,
		AllowExternalTools:        options.AllowExternalTools,
	}
}
