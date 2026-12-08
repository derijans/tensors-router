package proxy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"tensors-router/internal/cook"
)

const smallestMiBSizedSDCPPBudget = 1024

func validateSDCPPMemoryUnits(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	if fact.backendMode != BackendModeLlamaSDCPP {
		return nil
	}
	selected := selectedOptions(group, fact, options)
	issues := make([]cook.ValidationIssue, 0)
	for _, key := range []string{"sdmaxvram", "sdmaxram"} {
		amount, ok := numericOptionValue(selected[key])
		if !ok || amount < smallestMiBSizedSDCPPBudget {
			continue
		}
		issues = append(issues, cook.ValidationIssue{
			Severity: "warning",
			Code:     "sdcpp_memory_unit_gib",
			Message:  fmt.Sprintf("sd-server reads %s in GiB, so %s GiB looks like a MiB value; use a GiB value such as 8.", key, strconv.FormatFloat(amount, 'f', -1, 64)),
			NodeID:   group.nodeID,
			Field:    key,
		})
	}
	return issues
}

func numericOptionValue(value json.RawMessage) (float64, bool) {
	var number float64
	if json.Unmarshal(value, &number) == nil {
		return number, true
	}
	var text string
	if json.Unmarshal(value, &text) != nil {
		return 0, false
	}
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return number, err == nil
}
