package backendsettings

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tensors-router/internal/config"
)

type Kind string

const (
	KindString     Kind = "string"
	KindInteger    Kind = "integer"
	KindBoolean    Kind = "boolean"
	KindStringList Kind = "string_list"
)

type Applies string

const (
	AppliesAfterRouterRestart Applies = "router_restart"
	AppliesAtBackendStart     Applies = "backend_start"
	AppliesAtNextInstall      Applies = "next_install"
)

type Values map[string]string

type Field struct {
	Key         string
	BackendID   string
	Kind        Kind
	Applies     Applies
	Description string
	normalize   func(value string) (string, error)
	checkOnNode func(value string) error
	staysInFile func(value string) bool
	read        func(cfg config.Config) string
	write       func(cfg *config.Config, normalized string)
}

var fields = slices.Concat(generalFields(), koboldFields(), llamaFields(), sdcppFields(), whisperFields(), vllmFields())

func Fields() []Field {
	return slices.Clone(fields)
}

func (field Field) Read(cfg config.Config) string {
	return field.read(cfg)
}

func fieldFor(key string) (Field, bool) {
	for _, field := range fields {
		if field.Key == key {
			return field, true
		}
	}
	return Field{}, false
}

func normalizeValues(values Values) (Values, error) {
	normalized := make(Values, len(values))
	for key, value := range values {
		field, known := fieldFor(key)
		if !known {
			return nil, fmt.Errorf("unknown backend setting %q", key)
		}
		canonical, err := field.normalize(value)
		if err != nil {
			return nil, err
		}
		normalized[key] = canonical
	}
	return normalized, nil
}

type fieldText struct {
	key         string
	backendID   string
	applies     Applies
	description string
}

func (text fieldText) field(kind Kind) Field {
	return Field{Key: text.key, BackendID: text.backendID, Kind: kind, Applies: text.applies, Description: text.description}
}

func stringField(text fieldText, target func(*config.Config) *string) Field {
	field := text.field(KindString)
	field.normalize = func(value string) (string, error) { return strings.TrimSpace(value), nil }
	field.read = func(cfg config.Config) string { return *target(&cfg) }
	field.write = func(cfg *config.Config, normalized string) { *target(cfg) = normalized }
	return field
}

func integerField(text fieldText, target func(*config.Config) *int) Field {
	field := text.field(KindInteger)
	field.normalize = func(value string) (string, error) {
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return "", fmt.Errorf("%s must be a whole number", text.key)
		}
		return strconv.Itoa(parsed), nil
	}
	field.read = func(cfg config.Config) string { return strconv.Itoa(*target(&cfg)) }
	field.write = func(cfg *config.Config, normalized string) {
		parsed, _ := strconv.Atoi(normalized)
		*target(cfg) = parsed
	}
	return field
}

func booleanField(text fieldText, target func(*config.Config) *bool) Field {
	field := text.field(KindBoolean)
	field.normalize = func(value string) (string, error) {
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return "", fmt.Errorf("%s must be true or false", text.key)
		}
		return strconv.FormatBool(parsed), nil
	}
	field.read = func(cfg config.Config) string { return strconv.FormatBool(*target(&cfg)) }
	field.write = func(cfg *config.Config, normalized string) { *target(cfg) = normalized == "true" }
	return field
}

func stringListField(text fieldText, target func(*config.Config) *[]string) Field {
	field := text.field(KindStringList)
	field.normalize = func(value string) (string, error) {
		entries, err := decodeStringList(value)
		if err != nil {
			return "", fmt.Errorf("%s must be a JSON list of strings", text.key)
		}
		return encodeStringList(entries), nil
	}
	field.read = func(cfg config.Config) string { return encodeStringList(*target(&cfg)) }
	field.write = func(cfg *config.Config, normalized string) {
		entries, _ := decodeStringList(normalized)
		*target(cfg) = entries
	}
	return field
}

var errNotAStringList = errors.New("not a list of strings")

func decodeStringList(value string) ([]string, error) {
	var decoded []*string
	if err := json.Unmarshal([]byte(value), &decoded); err != nil {
		return nil, err
	}
	if decoded == nil || slices.Contains(decoded, nil) {
		return nil, errNotAStringList
	}
	entries := make([]string, len(decoded))
	for index, entry := range decoded {
		entries[index] = *entry
	}
	return entries, nil
}

func encodeStringList(entries []string) string {
	encoded, _ := json.Marshal(append([]string{}, entries...))
	return string(encoded)
}
