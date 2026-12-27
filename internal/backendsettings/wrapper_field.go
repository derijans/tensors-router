package backendsettings

import (
	"fmt"

	"tensors-router/internal/backendwrapper"
	"tensors-router/internal/config"
)

func wrapperDescription(backendName string) string {
	return fmt.Sprintf("Full path of a program that the router starts instead of %s, with the same arguments. It finds the selected %s in the environment variable %s. Empty: no wrapper.", backendName, backendName, backendwrapper.ProgramVariable)
}

func wrapperField(text fieldText, target func(*config.Config) *string) Field {
	field := stringField(text, target)
	field.checkOnNode = func(path string) error {
		if err := backendwrapper.CheckFile(path); err != nil {
			return fmt.Errorf("%s %w", text.key, err)
		}
		return nil
	}
	return field
}

func checkOnNode(normalized Values) error {
	for _, field := range fields {
		value, changed := normalized[field.Key]
		if !changed || field.checkOnNode == nil {
			continue
		}
		if err := field.checkOnNode(value); err != nil {
			return err
		}
	}
	return nil
}
