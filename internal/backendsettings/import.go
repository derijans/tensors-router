package backendsettings

import "tensors-router/internal/config"

type Import struct {
	Values      Values
	NotImported []string
}

func ImportFrom(cfg config.Config) (Import, error) {
	values := make(Values, len(fields))
	for _, field := range fields {
		values[field.Key] = field.read(cfg)
	}
	normalized, err := normalizeValues(values)
	return Import{Values: normalized, NotImported: cfg.ConfiguredEmbeddingsEndpoints()}, err
}
