package catalog

import (
	"fmt"
	"slices"
	"strings"

	"tensors-router/internal/backendmode"
)

const (
	DecisionTypeAuto = "auto"
	DecisionTypeNone = "none"
)

type DecisionCapability struct {
	Type          string `json:"type"`
	GeneratesText bool   `json:"generates_text,omitempty"`
}

var knownDecisionTypes = []string{
	"openjev",
	"lev",
	"kev",
	"nimble",
	"laya",
	"clef",
	"pplx-decider",
	"vllm-decision2",
	"vllm-d3",
	"lfm2-d1",
	"lfm2-d1-omni",
	"granite-switch",
	"h2o-lightning",
	"openbmb-minicpm-ocr-jev",
	"lfm3-d1",
	"lfm3-d1-omni",
	"cloudflare-clef-omni",
}

var textGeneratingDecisionTypes = map[string]bool{"granite-switch": true}

func KnownDecisionTypes() []string {
	return slices.Clone(knownDecisionTypes)
}

func (capabilities Capabilities) ServesDecisions() bool {
	return capabilities.Decisions != nil
}

func (capabilities Capabilities) GeneratesText(hasLLM bool) bool {
	return hasLLM && (capabilities.Decisions == nil || capabilities.Decisions.GeneratesText)
}

func (capabilities Capabilities) ServesOnlyDecisions(hasLLM bool) bool {
	return capabilities.ServesDecisions() && !capabilities.GeneratesText(hasLLM)
}

func decisionCapabilityForType(decisionType string) *DecisionCapability {
	if !slices.Contains(knownDecisionTypes, decisionType) {
		return nil
	}
	return &DecisionCapability{Type: decisionType, GeneratesText: textGeneratingDecisionTypes[decisionType]}
}

type decisionTypeVocabulary struct {
	backend string
	types   []string
}

var llamaDecisionTypeVocabulary = decisionTypeVocabulary{backend: "llama.cpp", types: knownDecisionTypes}

func DecisionTypesForBackend(mode string) []string {
	return slices.Clone(decisionTypeVocabularyForBackend(mode).types)
}

func DecisionTypeChoices(mode string) []string {
	return append([]string{DecisionTypeAuto, DecisionTypeNone}, DecisionTypesForBackend(mode)...)
}

func decisionTypeVocabularyForBackend(mode string) decisionTypeVocabulary {
	if mode == backendmode.VLLM {
		return vllmDecisionTypeVocabulary()
	}
	return llamaDecisionTypeVocabulary
}

func resolveDecisionType(override string, vocabulary decisionTypeVocabulary, detected func() string) (string, error) {
	switch override = strings.TrimSpace(override); override {
	case "", DecisionTypeAuto:
		return detected(), nil
	case DecisionTypeNone:
		return "", nil
	}
	if !slices.Contains(vocabulary.types, override) {
		return "", fmt.Errorf("decision_type %q is not a %s decision type", override, vocabulary.backend)
	}
	return override, nil
}

func markDecisionTypeFailure(model *Model, err error) {
	model.AssetState = "failed"
	model.AssetFailure = err.Error()
}

func cloneDecisionCapability(capability *DecisionCapability) *DecisionCapability {
	if capability == nil {
		return nil
	}
	cloned := *capability
	return &cloned
}
