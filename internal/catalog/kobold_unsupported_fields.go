package catalog

import (
	"bytes"
	"encoding/json"
	"strings"
)

type KoboldUnsupportedField struct {
	Keys   []string
	Code   string
	Reason string
}

type KoboldUnsupportedFieldMatch struct {
	Key   string
	Field KoboldUnsupportedField
}

var koboldUnsupportedFields = []KoboldUnsupportedField{
	{
		Keys:   []string{"agent", "agentload"},
		Code:   "kobold_agent_unsupported",
		Reason: "KoboldCpp opens an agent terminal and raises the context to 32768 when agent or agentload is set; the kobold backend does not support them.",
	},
	{
		Keys:   []string{"beavernetkey"},
		Code:   "kobold_beavernet_unsupported",
		Reason: "KoboldCpp runs BeaverNet jobs from remote users when beavernetkey is set, outside the router's lanes, queues, auth and analytics; the kobold backend does not support it.",
	},
	{
		Keys:   []string{"hordekey"},
		Code:   "kobold_horde_worker_unsupported",
		Reason: "KoboldCpp runs AI Horde jobs from remote users when hordekey is set, outside the router's lanes, queues, auth and analytics; the kobold backend does not support it.",
	},
}

func FirstKoboldUnsupportedField(values map[string]json.RawMessage) (KoboldUnsupportedFieldMatch, bool) {
	for _, field := range koboldUnsupportedFields {
		for _, key := range field.Keys {
			if koboldFieldIsSet(values[key]) {
				return KoboldUnsupportedFieldMatch{Key: key, Field: field}, true
			}
		}
	}
	return KoboldUnsupportedFieldMatch{}, false
}

func koboldFieldIsSet(value json.RawMessage) bool {
	value = bytes.TrimSpace(value)
	if len(value) == 0 || string(value) == "null" {
		return false
	}
	var enabled bool
	if json.Unmarshal(value, &enabled) == nil {
		return enabled
	}
	var number float64
	if json.Unmarshal(value, &number) == nil {
		return number != 0
	}
	var text string
	if json.Unmarshal(value, &text) == nil {
		return strings.TrimSpace(text) != ""
	}
	return true
}
