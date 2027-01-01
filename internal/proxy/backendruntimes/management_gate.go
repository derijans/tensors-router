package backendruntimes

import (
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendsettings"
)

func (component *Component) refusal(endpoint endpoint) error {
	if endpoint.requires == inAnyState {
		return nil
	}
	if component.deps.Draining() {
		return backendmanagement.ErrClosing
	}
	decision := component.settings.Decision()
	switch {
	case decision.Locked():
		return backendsettings.ErrLocked
	case endpoint.requires == whileEnabled && decision.Source != backendsettings.SourceDatabase:
		return backendsettings.ErrDisabled
	default:
		return nil
	}
}
