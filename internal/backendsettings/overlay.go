package backendsettings

import (
	"fmt"

	"tensors-router/internal/config"
)

func Overlay(cfg config.Config, stored Values) (config.Config, error) {
	effective := cfg.WithDefaultEmbeddingsEndpoints()
	for _, field := range fields {
		value, present := stored[field.Key]
		if !present {
			continue
		}
		normalized, err := field.normalize(value)
		if err != nil {
			return config.Config{}, fmt.Errorf("stored value is not usable: %w", err)
		}
		field.write(&effective, normalized)
	}
	return effective, nil
}
