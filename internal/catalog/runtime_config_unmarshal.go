package catalog

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

type runtimeConfigFields RuntimeConfig

var (
	runtimeConfigTypeName       = reflect.TypeFor[RuntimeConfig]().Name()
	runtimeConfigFieldsTypeName = reflect.TypeFor[runtimeConfigFields]().Name()
	runtimeConfigLenientIntKeys = jsonKeysOfFieldsTyped(reflect.TypeFor[RuntimeConfig](), reflect.TypeFor[LenientInt]())
)

func (config *RuntimeConfig) UnmarshalJSON(raw []byte) error {
	if err := firstUnparsableLenientInt(raw); err != nil {
		return err
	}
	err := json.Unmarshal(raw, (*runtimeConfigFields)(config))
	if typeError, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && typeError.Struct == runtimeConfigFieldsTypeName {
		typeError.Struct = runtimeConfigTypeName
	}
	return err
}

func firstUnparsableLenientInt(raw []byte) error {
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	for _, key := range runtimeConfigLenientIntKeys {
		for name, value := range values {
			if !strings.EqualFold(name, key) {
				continue
			}
			if _, err := parseLenientInt(value); err != nil {
				err.Struct = runtimeConfigTypeName
				err.Field = key
				return err
			}
		}
	}
	return nil
}

func jsonKeysOfFieldsTyped(structType, fieldType reflect.Type) []string {
	keys := make([]string, 0)
	for field := range structType.Fields() {
		if field.Type != fieldType {
			continue
		}
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		keys = append(keys, key)
	}
	return keys
}
