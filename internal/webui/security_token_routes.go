package webui

import (
	"net/http"
	"strings"
)

const (
	securityPath       = "/api/security/"
	routerSecurityPath = "/router/v1/site/security/"
)

func (server *Server) proxySecurity(w http.ResponseWriter, r *http.Request) {
	target := routerPathUnder(routerSecurityPath, r, securityPath)
	if changesOrRevealsTokens(r) {
		server.proxyAdminRoute(w, r, target)
		return
	}
	server.proxyRouter(w, r, r.Method, target)
}

func changesOrRevealsTokens(r *http.Request) bool {
	resource := strings.TrimPrefix(r.URL.Path, securityPath)
	if onNode, isRelayed := strings.CutPrefix(resource, "nodes/"); isRelayed {
		_, resource, _ = strings.Cut(onNode, "/")
	}
	return strings.HasPrefix(resource, "tokens/") || resource == "tokens" && r.Method != http.MethodGet
}
