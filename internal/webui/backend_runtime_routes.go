package webui

import (
	"errors"
	"net/http"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/transportbody"
)

const (
	backendRuntimesPath       = "/api/backend-runtimes"
	routerBackendRuntimesPath = "/router/v1/site/backend-runtimes"
	refusedAdminToken         = "the router did not accept the admin token"
)

var backendRuntimeRoutes = append([]apiRoute{
	{path: backendRuntimesPath, methods: []string{http.MethodGet}, handle: (*Server).proxyBackendRuntimes},
	{path: backendRuntimesPath + "/", prefix: true, methods: []string{http.MethodGet, http.MethodPost, http.MethodDelete}, handle: (*Server).proxyBackendRuntimes},
}, backendUploadRoutes()...)

func backendUploadRoutes() []apiRoute {
	var routes []apiRoute
	for _, kind := range backendkind.All() {
		routes = append(routes, apiRoute{
			path: backendRuntimesPath + "/" + kind.ID + "/upload", methods: []string{http.MethodPut},
			handle: (*Server).proxyBackendUpload, streamsBody: true,
		})
	}
	return routes
}

func routerBackendRuntimesTarget(r *http.Request) string {
	return routerPathUnder(routerBackendRuntimesPath, r, backendRuntimesPath)
}

func (server *Server) proxyBackendRuntimes(w http.ResponseWriter, r *http.Request) {
	server.proxyAdminRoute(w, r, routerBackendRuntimesTarget(r))
}

func (server *Server) proxyAdminRoute(w http.ResponseWriter, r *http.Request, path string) {
	request, hasBody, ok := server.newRouterProxyRequest(w, r, routerRequest{method: r.Method, path: path, token: server.tokenForAdminRoutes(r)})
	if !ok {
		return
	}
	if hasBody {
		request.Header.Set(headerContentType, mediaTypeJSON)
	}
	server.forwardToAdminRoute(w, request)
}

func (server *Server) proxyBackendUpload(w http.ResponseWriter, r *http.Request) {
	content := transportbody.NewArrivingBody(w, r.Body, transportbody.LongestUploadPause)
	defer content.Close()
	forwarding, cancel := content.ForwardingContext(r.Context())
	defer cancel(nil)
	r = r.WithContext(forwarding)
	r.Body = content
	request, _, ok := server.newRouterProxyRequest(w, r, routerRequest{method: r.Method, path: routerBackendRuntimesTarget(r), token: server.tokenForAdminRoutes(r), streamBody: true})
	if !ok {
		return
	}
	request.Header.Set(headerContentType, "application/octet-stream")
	request.Header.Set("Expect", "100-continue")
	server.forwardToAdminRoute(w, request)
}

func (server *Server) forwardToAdminRoute(w http.ResponseWriter, request *http.Request) {
	request.Header.Set("Accept", mediaTypeJSON)
	response, err := server.withoutRedirects().Do(request)
	switch {
	case errors.Is(err, transportbody.ErrBodyStalled):
		writeTypedWebError(w, http.StatusRequestTimeout, "upload_stalled", transportbody.ErrBodyStalled.Error())
	case err != nil:
		writeWebError(w, http.StatusBadGateway, err.Error())
	case response.StatusCode == http.StatusUnauthorized:
		_ = response.Body.Close()
		writeTypedWebError(w, http.StatusForbidden, "admin_token_required", refusedAdminToken)
	default:
		writeRouterResponse(w, response)
	}
}

func writeTypedWebError(w http.ResponseWriter, status int, errorType string, message string) {
	writeWebJSON(w, status, map[string]any{"error": map[string]string{"type": errorType, "message": message}})
}
