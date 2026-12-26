package backendsettings

import "strings"

const hiddenSecret = "(hidden)"

type FieldValue struct {
	Field
	Value     string
	FileValue string
}

func (manager *Manager) FieldValues() []FieldValue {
	effective := manager.Effective()
	values := make([]FieldValue, len(fields))
	for index, field := range fields {
		values[index] = FieldValue{
			Field:     field,
			Value:     field.withoutSecrets(field.read(effective)),
			FileValue: field.withoutSecrets(field.read(manager.file)),
		}
	}
	return values
}

func (field Field) withoutSecrets(value string) string {
	switch field.Kind {
	case KindString:
		if containsURLCredentials(value) {
			return hiddenSecret
		}
		return value
	case KindStringList:
		return withoutSecretArguments(field.Key, value)
	default:
		return value
	}
}

func withoutSecretArguments(key string, value string) string {
	arguments, err := decodeStringList(value)
	if err != nil {
		return hiddenSecret
	}
	shown := make([]string, len(arguments))
	followsSecretFlag := false
	for index, argument := range arguments {
		name, _, hasValue := strings.Cut(argument, "=")
		isSecret := rejectSecretArgument(key, argument) != nil
		isFlag := strings.HasPrefix(strings.TrimSpace(name), "-") && !containsURLCredentials(name)
		switch {
		case followsSecretFlag, isSecret && !isFlag:
			shown[index] = hiddenSecret
		case isSecret && hasValue:
			shown[index] = name + "=" + hiddenSecret
		default:
			shown[index] = argument
		}
		followsSecretFlag = isSecret && isFlag && !hasValue
	}
	return encodeStringList(shown)
}
