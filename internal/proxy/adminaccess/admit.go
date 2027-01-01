package adminaccess

import (
	"net/http"

	"tensors-router/internal/auth"
	"tensors-router/internal/openai"
)

const (
	tokenRequired        = "this needs an admin token, in every security profile"
	tokenDoesNotExistYet = "; this router has no admin token yet, so create one with the role Admin on the Security tab"
)

func Admit(w http.ResponseWriter, r *http.Request, adminTokenExists func() bool) bool {
	if auth.PrincipalFromContext(r.Context()).Admin {
		return true
	}
	message := tokenRequired
	if !adminTokenExists() {
		message += tokenDoesNotExistYet
	}
	openai.WriteError(w, http.StatusForbidden, "admin_token_required", message)
	return false
}
