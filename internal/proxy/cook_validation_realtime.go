package proxy

import "tensors-router/internal/cook"

func validateLlamaRealtime(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	if fact.backendMode != BackendModeLlamaSDCPP {
		return nil
	}
	selected := selectedOptions(group, fact, options)
	if !rawTruthy(selected["realtime"]) || rawTruthy(selected["mmproj"]) {
		return nil
	}
	return []cook.ValidationIssue{{
		Severity: "error",
		Code:     "llama_realtime_needs_mmproj",
		Message:  "llama-server serves realtime audio sessions only through an audio projector; set mmproj to an audio mmproj with a streaming encoder.",
		NodeID:   group.nodeID,
		Field:    "mmproj",
	}}
}
