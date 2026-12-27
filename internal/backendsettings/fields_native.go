package backendsettings

import (
	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
)

func llamaFields() []Field {
	return nativeServerFields("llama", backendkind.LlamaServer, func(cfg *config.Config) *config.NativeServerConfig { return &cfg.Llama })
}

func sdcppFields() []Field {
	return nativeServerFields("sdcpp", backendkind.SDServer, func(cfg *config.Config) *config.NativeServerConfig { return &cfg.SDCPP })
}

func whisperFields() []Field {
	return nativeServerFields("whispercpp", backendkind.WhisperServer, func(cfg *config.Config) *config.NativeServerConfig { return &cfg.WhisperCPP })
}

func nativeServerFields(section string, backendID string, server func(*config.Config) *config.NativeServerConfig) []Field {
	setting := func(key string, applies Applies, description string) fieldText {
		return fieldText{key: section + "." + key, backendID: backendID, applies: applies, description: description}
	}
	return []Field{
		stringField(setting("backend_url", AppliesAfterRouterRestart, "Loopback address the router starts "+backendID+" on. Port 0 picks a free port."),
			func(cfg *config.Config) *string { return &server(cfg).BackendURL }),
		stringField(setting("data_dir", AppliesAfterRouterRestart, "Working and data directory of "+backendID+"."),
			func(cfg *config.Config) *string { return &server(cfg).DataDir }),
		stringListField(setting("extra_args", AppliesAtBackendStart, "Additional "+backendID+" arguments."),
			func(cfg *config.Config) *[]string { return &server(cfg).ExtraArgs }),
		wrapperField(setting("wrapper_path", AppliesAtBackendStart, wrapperDescription(backendID)),
			func(cfg *config.Config) *string { return &server(cfg).WrapperPath }),
		booleanField(setting("hide_window", AppliesAtBackendStart, "Hides the "+backendID+" window where the platform supports it."),
			func(cfg *config.Config) *bool { return &server(cfg).HideWindow }),
	}
}
