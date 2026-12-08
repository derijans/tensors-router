package catalog

import (
	"encoding/json"
	"testing"
)

func TestKoboldUnsupportedFieldFindsEveryRefusedKey(t *testing.T) {
	for key, want := range map[string]string{
		"agent":        "kobold_agent_unsupported",
		"agentload":    "kobold_agent_unsupported",
		"beavernetkey": "kobold_beavernet_unsupported",
		"hordekey":     "kobold_horde_worker_unsupported",
	} {
		value := json.RawMessage(`"set"`)
		if key == "agent" {
			value = json.RawMessage(`true`)
		}
		found, ok := FirstKoboldUnsupportedField(map[string]json.RawMessage{"model_param": json.RawMessage(`"text.gguf"`), key: value})
		if !ok || found.Key != key || found.Field.Code != want || found.Field.Reason == "" {
			t.Fatalf("%s: found %#v ok=%v, want code %s", key, found, ok, want)
		}
	}
}

func TestKoboldUnsupportedFieldIgnoresUnsetValues(t *testing.T) {
	values := map[string]json.RawMessage{
		"agent":        json.RawMessage(`false`),
		"agentload":    json.RawMessage(`""`),
		"beavernetkey": json.RawMessage(`"  "`),
		"hordekey":     json.RawMessage(`null`),
	}
	if found, ok := FirstKoboldUnsupportedField(values); ok {
		t.Fatalf("unset fields were refused: %#v", found)
	}
}
