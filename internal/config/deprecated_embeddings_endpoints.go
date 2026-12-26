package config

func (cfg Config) ConfiguredEmbeddingsEndpoints() []string {
	configured := []string{}
	if cfg.Kobold.embeddingsBackendURLSet {
		configured = append(configured, "kobold.embeddings_backend_url")
	}
	if cfg.Llama.embeddingsBackendURLSet {
		configured = append(configured, "llama.embeddings_backend_url")
	}
	return configured
}

func (cfg Config) WithDefaultEmbeddingsEndpoints() Config {
	defaults := Defaults()
	cfg.Kobold.EmbeddingsBackendURL = defaults.Kobold.EmbeddingsBackendURL
	cfg.Llama.EmbeddingsBackendURL = defaults.Llama.EmbeddingsBackendURL
	return cfg
}
