package vllmconvert

import (
	"fmt"
	"slices"
	"strings"

	"tensors-router/internal/cook"
	"tensors-router/internal/vllmconversion"
)

const (
	convertedNameSuffix = "-vllm"
	nameTaken           = "name_taken"
)

func (component *Component) nameFor(assessed *assessment) (string, error) {
	taken, err := component.takenNames()
	if err != nil {
		return "", err
	}
	if assessed.request.Name == "" {
		wanted, err := cook.SanitizedID(assessed.config.ID + convertedNameSuffix)
		if err != nil {
			return "", invalid("%v", err)
		}
		return nextFreeName(wanted, taken), nil
	}
	name, err := cook.SanitizedID(assessed.request.Name)
	if err != nil {
		return "", invalid("the new name is not valid: %v", err)
	}
	if isTaken(name, taken) {
		assessed.blockers = append(assessed.blockers, vllmconversion.Problem{Code: nameTaken, Message: fmt.Sprintf("The name %q is already used on this node.", name)})
	}
	return name, nil
}

func (assessed *assessment) nameIsTaken() bool {
	return slices.ContainsFunc(assessed.blockers, func(blocker vllmconversion.Problem) bool { return blocker.Code == nameTaken })
}

func (component *Component) takenNames() ([]string, error) {
	taken, err := component.deps.TakenNames()
	return append(taken, component.waiting.names()...), err
}

func isTaken(name string, taken []string) bool {
	return slices.ContainsFunc(taken, func(used string) bool { return strings.EqualFold(used, name) })
}

func nextFreeName(wanted string, taken []string) string {
	number := 1
	for isTaken(numberedName(wanted, number), taken) {
		number++
	}
	return numberedName(wanted, number)
}

func numberedName(wanted string, number int) string {
	if number == 1 {
		return wanted
	}
	return fmt.Sprintf("%s-%d", wanted, number)
}
