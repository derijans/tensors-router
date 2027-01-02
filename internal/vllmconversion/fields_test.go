package vllmconversion

import (
	"encoding/json"
	"strings"
	"testing"

	"tensors-router/internal/cook"
)

func valueSetInAConfig(valueType string) json.RawMessage {
	switch valueType {
	case cook.ValueNumber:
		return json.RawMessage(`7`)
	case cook.ValueBool:
		return json.RawMessage(`true`)
	case cook.ValueStringList:
		return json.RawMessage(`["text"]`)
	case cook.ValueJSON:
		return json.RawMessage(`{"some":"value"}`)
	default:
		return json.RawMessage(`"some value"`)
	}
}

func mentions(report Report, field string) bool {
	for _, line := range report {
		if line.Field == field || strings.HasPrefix(line.Field, field+".") {
			return true
		}
	}
	return false
}

func TestEveryFieldTheRouterKnowsIsMentionedInTheReport(t *testing.T) {
	for _, option := range cook.OptionCatalog() {
		if option.Key == "backend_mode" {
			continue
		}
		t.Run(option.Key, func(t *testing.T) {
			content, err := json.Marshal(map[string]json.RawMessage{"model_param": json.RawMessage(`"/models/a.gguf"`), option.Key: valueSetInAConfig(option.ValueType)})
			if err != nil {
				t.Fatal(err)
			}
			source, err := ParseSource(content, "kobold")
			if err != nil {
				t.Fatal(err)
			}
			result, err := Convert(source, Target{})
			if err != nil {
				t.Fatal(err)
			}
			if !mentions(result.Report, option.Key) {
				t.Fatalf("%s is neither mapped nor listed as lost", option.Key)
			}
			if line, found := result.Report.Field(option.Key); found && line.Note == "The router does not know this field." {
				t.Fatalf("%s is a field of the router, but the conversion has no rule for it", option.Key)
			}
		})
	}
}

func TestUnknownFieldIsListedWithoutItsValue(t *testing.T) {
	source, err := ParseSource([]byte(`{"model_param":"/models/a.gguf","brand_new_setting":"private"}`), "kobold")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Convert(source, Target{})
	if err != nil {
		t.Fatal(err)
	}
	line, found := result.Report.Field("brand_new_setting")
	if !found || line.Group != GroupLost || line.Old != "" {
		t.Fatalf("unknown field = %#v, found %v", line, found)
	}
}

func TestSecretsOfTheOldConfigStayOutOfReportAndNewConfig(t *testing.T) {
	source, err := ParseSource([]byte(`{"model_param":"/models/a.gguf","password":"hunter2","adminpassword":"hunter2","api_key_file":"hunter2","hordekey":"hunter2","mcp_enabled":true,"mcp_servers":[{"name":"a","definition":{"headers":{"Authorization":"hunter2"}}}]}`), "kobold")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Convert(source, Target{})
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]any{"report": result.Report, "config": result.Config} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), "hunter2") {
			t.Errorf("%s contains a secret: %s", name, encoded)
		}
	}
	if line, _ := result.Report.Field("password"); line.Group != GroupLost || line.Old != hiddenValue {
		t.Errorf("password line = %#v", line)
	}
}
