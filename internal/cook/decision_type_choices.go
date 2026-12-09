package cook

import (
	"slices"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
)

var decisionTypeBackends = []string{backendmode.Kobold, backendmode.LlamaSDCPP, backendmode.VLLM}

func decisionTypeMeta() optionMetadata {
	metadata := meta(decisionTypeChoices(), "", catalog.DecisionTypeAuto, SourceLlamaCPPServer, "")
	metadata.choicesByBackend = decisionTypeChoicesByBackend()
	return metadata
}

func decisionTypeChoices() []string {
	choices := []string{}
	for _, mode := range decisionTypeBackends {
		for _, choice := range catalog.DecisionTypeChoices(mode) {
			if !slices.Contains(choices, choice) {
				choices = append(choices, choice)
			}
		}
	}
	return choices
}

func decisionTypeChoicesByBackend() map[string][]string {
	choices := make(map[string][]string, len(decisionTypeBackends))
	for _, mode := range decisionTypeBackends {
		choices[mode] = catalog.DecisionTypeChoices(mode)
	}
	return choices
}
