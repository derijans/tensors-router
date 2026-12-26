package backendsettings

import (
	"errors"

	"tensors-router/internal/config"
)

type InvalidSettingsError struct {
	cause error
}

func (invalid *InvalidSettingsError) Error() string { return invalid.cause.Error() }

func (invalid *InvalidSettingsError) Unwrap() error { return invalid.cause }

func asInvalidSettings(err error) error {
	var invalid *InvalidSettingsError
	if err == nil || errors.As(err, &invalid) {
		return err
	}
	return &InvalidSettingsError{cause: err}
}

type resolution struct {
	decision  Decision
	effective config.Config
}

func resolve(file config.Config, state State) (resolution, error) {
	decision := Decide(state.Switch, file.Backend.ForceDisableBackendManagement)
	if decision.Source == SourceConfigFile {
		return resolution{decision: decision, effective: file}, asInvalidSettings(file.CheckFileBackends())
	}
	effective, err := checkedOverlay(file, state.Values)
	return resolution{decision: decision, effective: effective}, err
}

func checkedOverlay(file config.Config, stored Values) (config.Config, error) {
	effective, err := Overlay(file, stored)
	if err != nil {
		return config.Config{}, asInvalidSettings(err)
	}
	return effective, asInvalidSettings(Check(effective))
}

func keysPendingRouterRestart(running config.Config, next config.Config) []string {
	pending := []string{}
	for _, field := range fields {
		if field.Applies == AppliesAfterRouterRestart && field.read(running) != field.read(next) {
			pending = append(pending, field.Key)
		}
	}
	return pending
}
