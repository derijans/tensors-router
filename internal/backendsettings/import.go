package backendsettings

import "tensors-router/internal/config"

type Import struct {
	Values      Values
	NotImported []string
}

func ImportFrom(cfg config.Config) (Import, error) {
	values := make(Values, len(fields))
	notImported := cfg.ConfiguredEmbeddingsEndpoints()
	for _, field := range fields {
		value := field.read(cfg)
		if field.staysInFile != nil && field.staysInFile(value) {
			notImported = append(notImported, field.Key)
			continue
		}
		values[field.Key] = value
	}
	normalized, err := normalizeValues(values)
	return Import{Values: normalized, NotImported: notImported}, err
}
