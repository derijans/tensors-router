package proxy

import (
	"tensors-router/internal/catalog"
	"tensors-router/internal/cook"
)

func validateDecisionDefault(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	selected := selectedOptions(group, fact, options)
	if !rawTruthy(selected[catalog.DecisionDefaultKey]) || groupServesDecisions(group, fact, selected) {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "warning",
		Code:     "decision_default_without_decision_model",
		Message:  catalog.DecisionDefaultKey + " has no effect: this config has no decision model, so selectorless /v1/systemone never picks it.",
		NodeID:   group.nodeID,
		Field:    catalog.DecisionDefaultKey,
	}}
}
