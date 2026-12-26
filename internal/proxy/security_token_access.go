package proxy

import (
	"net/http"
	"strings"

	"tensors-router/internal/auth"
	"tensors-router/internal/credentialstore"
	"tensors-router/internal/openai"
)

const (
	adminTokenProtectsTokens = "this router has an admin token, so creating, deleting and revealing tokens needs an admin token in every security profile"
	slaveProtectsTokens      = "a slave creates, deletes and reveals tokens only with an admin token; create its first one from the master or with \"tensors-router security token create\""
)

func (admin *securityAdmin) refuseTokenAccess(w http.ResponseWriter, r *http.Request) bool {
	if admin.managedByMaster {
		return refuseWithoutAdminToken(w, r, admin.credentials, slaveProtectsTokens)
	}
	return refuseOnceAdminTokenExists(w, r, admin.credentials)
}

func refuseOnceAdminTokenExists(w http.ResponseWriter, r *http.Request, credentials *credentialstore.Live) bool {
	return len(credentials.KeyHashes().Admin) > 0 && refuseWithoutAdminToken(w, r, credentials, adminTokenProtectsTokens)
}

func refuseWithoutAdminToken(w http.ResponseWriter, r *http.Request, credentials *credentialstore.Live, reason string) bool {
	if auth.PrincipalFor(r.Header.Get("Authorization"), credentials.KeyHashes()).Admin {
		return false
	}
	openai.WriteError(w, http.StatusForbidden, "admin_token_required", reason)
	return true
}

func relayTouchesTokens(suffix string) bool {
	collection, _, _ := strings.Cut(suffix, "/")
	return collection == "tokens"
}
