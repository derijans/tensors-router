package vllmconversion

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"tensors-router/internal/backendmode"
)

const llamaFieldPrefix = "llama_"

type Source struct {
	BackendMode  string
	values       map[string]json.RawMessage
	writtenNames map[string]string
}

func ParseSource(content []byte, defaultBackendMode string) (Source, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		return Source{}, fmt.Errorf("read the model config: %w", err)
	}
	values, writtenNames := make(map[string]json.RawMessage, len(fields)), map[string]string{}
	maps.Copy(values, fields)
	for field, value := range fields {
		if plain, prefixed := strings.CutPrefix(field, llamaFieldPrefix); prefixed {
			values[plain], writtenNames[plain] = value, field
			delete(values, field)
		}
	}
	source := Source{values: values, writtenNames: writtenNames}
	mode, err := backendmode.Resolve(source.text(backendmode.Key), defaultBackendMode)
	if err != nil {
		return Source{}, err
	}
	source.BackendMode = mode
	return source, nil
}

func (source Source) Convertible() bool {
	return source.BackendMode != backendmode.VLLM
}

func (source Source) TextModelPath() string {
	if path := source.text("model_param"); path != "" {
		return path
	}
	if paths := source.texts("model"); len(paths) > 0 {
		return paths[0]
	}
	return ""
}

func (source Source) textModelField() string {
	if source.text("model_param") == "" && len(source.texts("model")) > 0 {
		return "model"
	}
	return "model_param"
}

func (source Source) NamesSeveralModelFiles() bool {
	return len(source.texts("model")) > 1 || !isEmptyValue(source.values["shard"])
}

func (source Source) projector() string {
	value := source.values["mmproj"]
	if isEmptyValue(value) {
		return ""
	}
	return shownValue("mmproj", value)
}

func (source Source) ModelIsUnresolved() bool {
	for _, field := range []string{"model_param", "model"} {
		if !isEmptyValue(source.values[field+"_hash"]) {
			return true
		}
	}
	return false
}

func (source Source) nameInConfig(field string) string {
	if written, renamed := source.writtenNames[field]; renamed {
		return written
	}
	return field
}

func (source Source) fieldsWithValues() []string {
	fields := make([]string, 0, len(source.values))
	for field, value := range source.values {
		if !isEmptyValue(value) {
			fields = append(fields, field)
		}
	}
	slices.Sort(fields)
	return fields
}

func (source Source) text(field string) string {
	var text string
	if json.Unmarshal(source.values[field], &text) != nil {
		return ""
	}
	return strings.TrimSpace(text)
}

func (source Source) texts(field string) []string {
	if text := source.text(field); text != "" {
		return []string{text}
	}
	var several []string
	if json.Unmarshal(source.values[field], &several) != nil {
		return nil
	}
	return slices.DeleteFunc(several, func(text string) bool { return strings.TrimSpace(text) == "" })
}

func (source Source) number(field string) int {
	token := strings.Trim(strings.TrimSpace(string(source.values[field])), `"`)
	number, err := strconv.ParseFloat(token, 64)
	if err != nil {
		return 0
	}
	return int(number)
}

func isEmptyValue(value json.RawMessage) bool {
	switch strings.TrimSpace(string(value)) {
	case "", "null", "false", "0", "0.0", `""`, "[]", "{}", `[""]`:
		return true
	default:
		return false
	}
}
