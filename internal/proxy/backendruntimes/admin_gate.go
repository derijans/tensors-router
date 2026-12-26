package backendruntimes

import (
	"net/http"

	"tensors-router/internal/auth"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/openai"
)

const (
	adminTokenRequired        = "this needs an admin token, in every security profile"
	adminTokenDoesNotExistYet = "; this router has no admin token yet, so create one with the role Admin on the Security tab"
)

func (component *Component) admitAdmin(w http.ResponseWriter, r *http.Request) bool {
	if auth.PrincipalFromContext(r.Context()).Admin {
		return true
	}
	message := adminTokenRequired
	if !component.deps.AdminTokenExists() {
		message += adminTokenDoesNotExistYet
	}
	openai.WriteError(w, http.StatusForbidden, "admin_token_required", message)
	return false
}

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
