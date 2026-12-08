package native

import (
	"fmt"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
)

func validateSDCPPRemovedOptions(metadata catalog.RuntimeConfig) error {
	for _, option := range catalog.RemovedOptionsFor(backendmode.LlamaSDCPP) {
		if option.Effect == catalog.RemovedOptionRejected && option.IsSetIn(metadata) {
			return fmt.Errorf("sd.cpp config sets %s, which stable-diffusion.cpp %s removed: %s", option.Key, option.RemovedIn, option.Reason)
		}
	}
	return nil
}
