package vllmconversion

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

type Group string

const (
	GroupKept     Group = "kept"
	GroupChanged  Group = "changed"
	GroupLost     Group = "lost"
	GroupUnneeded Group = "unneeded"
)

const (
	maximumShownValueLength = 160
	hiddenValue             = "(set, not shown)"
)

type Line struct {
	Field             string `json:"field"`
	Group             Group  `json:"group"`
	Old               string `json:"old,omitempty"`
	New               string `json:"new,omitempty"`
	Note              string `json:"note,omitempty"`
	NeedsConfirmation bool   `json:"needs_confirmation,omitempty"`
}

type Report []Line

func (report Report) UnconfirmedLosses(confirmed []string) []string {
	var missing []string
	for _, line := range report {
		if line.NeedsConfirmation && !slices.Contains(confirmed, line.Field) {
			missing = append(missing, line.Field)
		}
	}
	return missing
}

func (report Report) Field(name string) (Line, bool) {
	for _, line := range report {
		if line.Field == name {
			return line, true
		}
	}
	return Line{}, false
}

var secretFieldParts = []string{"password", "secret", "api_key", "apikey", "hordekey", "ssl", "mcp_servers", "mcpfile"}

func isSecret(field string) bool {
	lowered := strings.ToLower(field)
	return strings.HasSuffix(lowered, "token") || slices.ContainsFunc(secretFieldParts, func(part string) bool { return strings.Contains(lowered, part) })
}

func shownValue(field string, value json.RawMessage) string {
	if isSecret(field) {
		return hiddenValue
	}
	var text string
	if json.Unmarshal(value, &text) != nil {
		var compact bytes.Buffer
		if json.Compact(&compact, value) != nil {
			return ""
		}
		text = compact.String()
	}
	if characters := []rune(text); len(characters) > maximumShownValueLength {
		return string(characters[:maximumShownValueLength]) + "..."
	}
	return text
}
