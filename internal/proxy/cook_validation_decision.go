package proxy

import (
	"encoding/json"
	"fmt"
	"slices"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cook"
)

const decisionTypeOption = "decision_type"

func validateDecisionType(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	value, present := selectedOptions(group, fact, options)[decisionTypeOption]
	choices := decisionTypeChoicesForBackend(fact.backendMode)
	if !present || decisionTypeAccepted(value, choices) {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "error",
		Code:     "unknown_decision_type",
		Message:  fmt.Sprintf("decision_type %s is not one of %v.", value, choices),
		NodeID:   group.nodeID,
		Field:    decisionTypeOption,
	}}
}

func decisionTypeAccepted(value json.RawMessage, choices []string) bool {
	var decisionType string
	if err := json.Unmarshal(value, &decisionType); err != nil {
		return false
	}
	return decisionType == "" || slices.Contains(choices, decisionType)
}

func decisionTypeChoicesForBackend(mode string) []string {
	return append([]string{catalog.DecisionTypeAuto, catalog.DecisionTypeNone}, catalog.DecisionTypesForBackend(mode)...)
}

type decisionCapabilityDetector interface {
	DetectedDecisionCapability(textModelPath string) *catalog.DecisionCapability
}

func validateKoboldDecisionModel(group cookGroup, fact cookNodeFacts) []cook.ValidationIssue {
	if fact.backendMode != BackendModeKobold {
		return nil
	}
	for _, component := range group.components {
		if component.Kind != cook.KindText {
			continue
		}
		if decision := fact.textComponentDecision(component); isDecisionOnly(decision) {
			return []cook.ValidationIssue{{
				Severity: "error",
				Code:     "kobold_decision_model_unsupported",
				Message:  fmt.Sprintf("The text model is a %s decision model that does not generate text. KoboldCpp has no decision API; use backend_mode: llama_sdcpp.", decision.Type),
				NodeID:   group.nodeID,
				Field:    "model_param",
			}}
		}
	}
	return nil
}

func (fact cookNodeFacts) textComponentDecision(component cook.Component) *catalog.DecisionCapability {
	switch component.Source {
	case cook.SourceConfig:
		if model, ok := componentModel(fact.models, component); ok {
			return model.Capabilities.Decisions
		}
	case cook.SourceFile:
		if fact.rawFileDecision != nil {
			return fact.rawFileDecision(component.FilePath)
		}
	}
	return nil
}

func isDecisionOnly(decision *catalog.DecisionCapability) bool {
	return decision != nil && !decision.GeneratesText
}

func (service *Service) rawFileDecisionCapability(path string) *catalog.DecisionCapability {
	detector, ok := service.catalog.(decisionCapabilityDetector)
	if !ok {
		return nil
	}
	resolved, err := cook.Writer{FileRoots: service.assets.fileRoots}.ResolveRawFile(path)
	if err != nil {
		return nil
	}
	return detector.DetectedDecisionCapability(resolved)
}
