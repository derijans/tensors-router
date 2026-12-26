package backendsettings

import "tensors-router/internal/config"

func generalFields() []Field {
	return []Field{
		stringField(fieldText{
			key:         "backend.mode",
			applies:     AppliesAfterRouterRestart,
			description: "Default backend family: kobold, llama_sdcpp or vllm. A model configuration can override it.",
		}, func(cfg *config.Config) *string { return &cfg.Backend.Mode }),
	}
}
