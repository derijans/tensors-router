package proxy

import (
	"encoding/json"
	"slices"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cook"
)

func validateRunSeparate(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	selected := selectedOptions(group, fact, options)
	issues := validateSeparateEmbeddingRuntime(group, fact, options)
	issues = append(issues, legacyRunEmbedSeparateIssues(group, selected)...)
	issues = append(issues, ineffectiveRunSeparateIssues(group, fact, selected)...)
	return append(issues, koboldDecisionRunSeparateIssues(group, fact, selected)...)
}

func validateSeparateEmbeddingRuntime(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	selected := selectedOptions(group, fact, options)
	if !rawTruthy(selected[catalog.LegacyRunEmbedSeparateKey]) || rawTruthy(selected["embeddingsmodel"]) {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "error",
		Code:     "separate_embeddings_model_required",
		Message:  "A separate embedding runtime requires embeddingsmodel.",
		NodeID:   group.nodeID,
		Field:    "embeddingsmodel",
	}}
}

func legacyRunEmbedSeparateIssues(group cookGroup, selected cook.Options) []cook.ValidationIssue {
	if _, present := selected[catalog.LegacyRunEmbedSeparateKey]; !present {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "warning",
		Code:     "run_embed_separate_deprecated",
		Message:  "run_embed_separate is deprecated; use router_run_separate. Saving this config writes router_run_separate in its place.",
		NodeID:   group.nodeID,
		Field:    catalog.LegacyRunEmbedSeparateKey,
	}}
}

func ineffectiveRunSeparateIssues(group cookGroup, fact cookNodeFacts, selected cook.Options) []cook.ValidationIssue {
	if !rawTruthy(selected[catalog.RunSeparateKey]) || !backendSplitsComponents(fact.backendMode) {
		return nil
	}
	if groupHasKind(group, cook.KindEmbeddings) || rawTruthy(selected["embeddingsmodel"]) || groupServesDecisions(group, fact, selected) {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "warning",
		Code:     "run_separate_has_no_effect",
		Message:  "router_run_separate has no effect: this config has no embeddingsmodel and no decision model to run in its own process.",
		NodeID:   group.nodeID,
		Field:    catalog.RunSeparateKey,
	}}
}

func koboldDecisionRunSeparateIssues(group cookGroup, fact cookNodeFacts, selected cook.Options) []cook.ValidationIssue {
	if fact.backendMode != BackendModeKobold {
		return nil
	}
	enabledKey, enabled := enabledRunSeparateKey(selected)
	if !enabled || !groupServesDecisions(group, fact, selected) {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "warning",
		Code:     "run_separate_decision_ignored_on_kobold",
		Message:  "KoboldCpp has no decision API, so the decision model does not run in its own process; use backend_mode: llama_sdcpp to keep it resident.",
		NodeID:   group.nodeID,
		Field:    enabledKey,
	}}
}

func backendSplitsComponents(mode string) bool {
	return mode == BackendModeKobold || mode == BackendModeLlamaSDCPP
}

func enabledRunSeparateKey(selected cook.Options) (string, bool) {
	for _, key := range []string{catalog.RunSeparateKey, catalog.LegacyRunEmbedSeparateKey} {
		if rawTruthy(selected[key]) {
			return key, true
		}
	}
	return "", false
}

func groupServesDecisions(group cookGroup, fact cookNodeFacts, selected cook.Options) bool {
	switch explicitDecisionType(selected[decisionTypeOption]) {
	case "", catalog.DecisionTypeAuto:
		return slices.ContainsFunc(group.components, func(component cook.Component) bool {
			return component.Kind == cook.KindText && fact.textComponentDecision(component) != nil
		})
	case catalog.DecisionTypeNone:
		return false
	default:
		return true
	}
}

func explicitDecisionType(value json.RawMessage) string {
	var decisionType string
	if json.Unmarshal(value, &decisionType) != nil {
		return ""
	}
	return decisionType
}
