package catalog

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
)

type LenientInt int

func (value *LenientInt) UnmarshalJSON(raw []byte) error {
	parsed, err := parseLenientInt(raw)
	if err != nil {
		return err
	}
	*value = parsed
	return nil
}

func parseLenientInt(raw []byte) (LenientInt, *json.UnmarshalTypeError) {
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return LenientInt(number), nil
	}
	var quoted string
	if err := json.Unmarshal(raw, &quoted); err != nil {
		return 0, notAWholeNumber(string(raw))
	}
	trimmed := strings.TrimSpace(quoted)
	if trimmed == "" {
		return 0, nil
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, notAWholeNumber("string " + strconv.Quote(quoted))
	}
	return LenientInt(parsed), nil
}

func notAWholeNumber(value string) *json.UnmarshalTypeError {
	return &json.UnmarshalTypeError{Value: value, Type: reflect.TypeFor[int]()}
}
