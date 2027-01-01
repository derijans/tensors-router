package backendruntimes

import (
	"net/http"
	"strings"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/openai"
	"tensors-router/internal/proxy/adminaccess"
	"tensors-router/internal/proxy/routing"
)

func (component *Component) Routes() []routing.Route {
	return append(routesUnder(SitePath, component.serveSite), routing.ClusterOnly(routesUnder(NodePath, component.serveNode))...)
}

type requestHandler func(w http.ResponseWriter, r *http.Request, endpoint endpoint, target target)

func routesUnder(root string, handle requestHandler) []routing.Route {
	var routes []routing.Route
	for _, endpoint := range endpoints {
		for _, backendID := range endpoint.backendIDs() {
			routes = append(routes, endpoint.route(root, backendID, handle))
		}
	}
	return routes
}

func (endpoint endpoint) backendIDs() []string {
	if !strings.Contains(endpoint.pattern, backendPlaceholder) {
		return []string{""}
	}
	var ids []string
	for _, kind := range backendkind.All() {
		ids = append(ids, kind.ID)
	}
	return ids
}

func (endpoint endpoint) route(root string, backendID string, handle requestHandler) routing.Route {
	handler := func(w http.ResponseWriter, r *http.Request) {
		target, matches := endpoint.targetIn(backendID, strings.TrimPrefix(r.URL.Path, root))
		if !matches {
			openai.WriteEndpointNotFound(w)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		handle(w, r, endpoint, target)
	}
	path := root + endpoint.forBackend(backendID)
	route := routing.Exact(endpoint.method, path, handler)
	if before, after, namesInstallation := strings.Cut(path, installationPlaceholder); namesInstallation {
		route = routing.PrefixSuffix(endpoint.method, before, after, handler)
	}
	route.StreamsBody = endpoint.streamsBody
	return route
}

func (component *Component) serveSite(w http.ResponseWriter, r *http.Request, endpoint endpoint, target target) {
	if !component.available() || !component.deps.SiteControlAllowed() {
		openai.WriteEndpointNotFound(w)
		return
	}
	if endpoint.needsAdmin && !adminaccess.Admit(w, r, component.deps.AdminTokenExists) {
		return
	}
	nodeID := strings.TrimSpace(r.URL.Query().Get("node_id"))
	if nodeID == "" || nodeID == component.deps.NodeID() {
		component.serveHere(w, r, endpoint, target)
		return
	}
	component.relay(w, r, endpoint, target, nodeID)
}

func (component *Component) serveNode(w http.ResponseWriter, r *http.Request, endpoint endpoint, target target) {
	if !component.available() || !component.deps.ManagedByMaster() {
		openai.WriteEndpointNotFound(w)
		return
	}
	component.serveHere(w, r, endpoint, target)
}

func (component *Component) serveHere(w http.ResponseWriter, r *http.Request, endpoint endpoint, target target) {
	if err := component.refusal(endpoint); err != nil {
		writeError(w, err)
		return
	}
	endpoint.handle(component, w, r, target)
}
