package catalog

import "encoding/json"

const DecisionDefaultKey = "router_decision_default"

const invalidDecisionDefaultFailure = DecisionDefaultKey + " must be true or false"

func applyDecisionDefault(model *Model, options map[string]json.RawMessage) {
	raw, present := options[DecisionDefaultKey]
	if !present {
		return
	}
	var marked LenientBool
	if err := json.Unmarshal(raw, &marked); err != nil {
		model.AssetState = "failed"
		model.AssetFailure = invalidDecisionDefaultFailure
		return
	}
	model.DecisionDefault = bool(marked)
}

func withoutDecisionDefault(decodedConfig any) any {
	if options, isObject := decodedConfig.(map[string]any); isObject {
		delete(options, DecisionDefaultKey)
	}
	return decodedConfig
}
