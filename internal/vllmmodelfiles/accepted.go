package vllmmodelfiles

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

const (
	MaximumFileBytes = 64 << 20
	MaximumSetBytes  = 128 << 20

	modelConfigName      = "config.json"
	generationConfigName = "generation_config.json"
	tokenizerConfigName  = "tokenizer_config.json"
)

var acceptedNames = []string{
	modelConfigName, generationConfigName, "tokenizer.json", "tokenizer.model", tokenizerConfigName, "special_tokens_map.json",
	"added_tokens.json", "vocab.json", "vocab.txt", "merges.txt", "chat_template.jinja", "chat_template.json",
	"preprocessor_config.json", "processor_config.json",
}

func AcceptedNames() []string {
	return slices.Clone(acceptedNames)
}

func IsAccepted(name string) bool {
	return slices.Contains(acceptedNames, name)
}

func MissingParts(names []string) []string {
	var missing []string
	if !slices.Contains(names, modelConfigName) {
		missing = append(missing, modelConfigName)
	}
	if !hasTokenizer(names) {
		missing = append(missing, "tokenizer.json")
	}
	return missing
}

type RefusedFileError struct {
	Name   string
	Reason string
}

func (refused RefusedFileError) Error() string {
	return fmt.Sprintf("%q was refused: %s", refused.Name, refused.Reason)
}

func acceptName(name string) error {
	if name != path.Base(name) || strings.ContainsAny(name, `\/:`) {
		return RefusedFileError{Name: name, Reason: "a file name must not contain a folder"}
	}
	if !IsAccepted(name) {
		return RefusedFileError{Name: name, Reason: "only config and tokenizer files are accepted"}
	}
	return nil
}

func DescribesModel(name string) bool {
	switch name {
	case modelConfigName, generationConfigName, tokenizerConfigName, "chat_template.jinja", "chat_template.json":
		return true
	default:
		return false
	}
}
