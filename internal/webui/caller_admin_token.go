package webui

import (
	"net/http"
	"strings"
)

const callerAdminTokenHeader = "X-Router-Admin-Token"

func (server *Server) tokenForAdminRoutes(r *http.Request) string {
	if typed := strings.TrimSpace(r.Header.Get(callerAdminTokenHeader)); typed != "" {
		return typed
	}
	if server.authenticationRequired() {
		return server.routerToken()
	}
	return ""
}

func (server *Server) routerToken() string {
	return strings.TrimSpace(server.config.Router.Token)
}
