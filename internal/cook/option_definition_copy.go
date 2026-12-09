package cook

import "slices"

func (definition OptionDefinition) detached() OptionDefinition {
	definition.Choices = slices.Clone(definition.Choices)
	definition.Backends = slices.Clone(definition.Backends)
	definition.ChoicesByBackend = cloneChoicesByBackend(definition.ChoicesByBackend)
	return definition
}

func cloneChoicesByBackend(choices map[string][]string) map[string][]string {
	if len(choices) == 0 {
		return nil
	}
	cloned := make(map[string][]string, len(choices))
	for mode, modeChoices := range choices {
		cloned[mode] = slices.Clone(modeChoices)
	}
	return cloned
}
