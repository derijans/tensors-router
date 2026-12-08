package proxy

import (
	"fmt"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cook"
)

func validateRemovedBackendOptions(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	selected := selectedOptions(group, fact, options)
	issues := make([]cook.ValidationIssue, 0)
	for _, option := range catalog.RemovedOptionsFor(fact.backendMode) {
		if rawTruthy(selected[option.Key]) {
			issues = append(issues, removedBackendOptionIssue(group, option))
		}
	}
	return issues
}

func removedBackendOptionIssue(group cookGroup, option catalog.RemovedOption) cook.ValidationIssue {
	if option.Effect == catalog.RemovedOptionRejected {
		return cook.ValidationIssue{
			Severity: "error",
			Code:     "backend_option_removed",
			Message:  fmt.Sprintf("%s was removed in %s and the backend refuses to start with it: %s.", option.Key, option.RemovedIn, option.Reason),
			NodeID:   group.nodeID,
			Field:    option.Key,
		}
	}
	return cook.ValidationIssue{
		Severity: "warning",
		Code:     "backend_option_ignored",
		Message:  fmt.Sprintf("%s has no effect since %s and the router does not pass it: %s.", option.Key, option.RemovedIn, option.Reason),
		NodeID:   group.nodeID,
		Field:    option.Key,
	}
}
