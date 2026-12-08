package openai

import "tensors-router/internal/catalog"

const (
	outputModalityText      = "text"
	outputModalityDecisions = "decisions"
)

func decisionArchitecture(decisions *catalog.DecisionCapability) *ModelArchitecture {
	if decisions == nil {
		return nil
	}
	if decisions.GeneratesText {
		return &ModelArchitecture{OutputModalities: []string{outputModalityText, outputModalityDecisions}}
	}
	return &ModelArchitecture{OutputModalities: []string{outputModalityDecisions}}
}
