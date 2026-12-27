package backendsettings

import (
	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
)

func koboldFields() []Field {
	setting := func(key string, applies Applies, description string) fieldText {
		return fieldText{key: "kobold." + key, backendID: backendkind.KoboldCPP, applies: applies, description: description}
	}
	return []Field{
		stringField(setting("backend_url", AppliesAfterRouterRestart, "Loopback address the router starts KoboldCpp on. Port 0 picks a free port."),
			func(cfg *config.Config) *string { return &cfg.Kobold.BackendURL }),
		stringField(setting("data_dir", AppliesAfterRouterRestart, "Working and data directory of KoboldCpp."),
			func(cfg *config.Config) *string { return &cfg.Kobold.DataDir }),
		stringListField(setting("extra_args", AppliesAtBackendStart, "Additional KoboldCpp arguments."),
			func(cfg *config.Config) *[]string { return &cfg.Kobold.ExtraArgs }),
		wrapperField(setting("wrapper_path", AppliesAtBackendStart, wrapperDescription("KoboldCpp")),
			func(cfg *config.Config) *string { return &cfg.Kobold.WrapperPath }),
		booleanField(setting("hide_window", AppliesAtBackendStart, "Hides the KoboldCpp window where the platform supports it."),
			func(cfg *config.Config) *bool { return &cfg.Kobold.HideWindow }),
		integerField(setting("multiuser", AppliesAtBackendStart, "Requests KoboldCpp accepts into its queue."),
			func(cfg *config.Config) *int { return &cfg.Kobold.Multiuser }),
		booleanField(setting("quiet", AppliesAtBackendStart, "Keeps prompts and answers out of the KoboldCpp output."),
			func(cfg *config.Config) *bool { return &cfg.Kobold.Quiet }),
		booleanField(setting("skip_launcher", AppliesAtBackendStart, "Skips the KoboldCpp launcher window."),
			func(cfg *config.Config) *bool { return &cfg.Kobold.SkipLauncher }),
		booleanField(setting("no_model", AppliesAtBackendStart, "Starts KoboldCpp without a model so the router controls model loading."),
			func(cfg *config.Config) *bool { return &cfg.Kobold.NoModel }),
	}
}
