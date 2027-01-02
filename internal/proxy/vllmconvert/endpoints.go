package vllmconvert

import (
	"context"
	"net/http"
	"time"

	"tensors-router/internal/proxy/routing"
	"tensors-router/internal/siteapi"
)

const (
	SitePath = "/router/v1/site/vllm-conversions"
	NodePath = "/router/v1/node/site/vllm-conversions"

	uploadPath = "/drafts/file"

	quickRelayLimit   = 2 * time.Minute
	fetchRelayLimit   = 10 * time.Minute
	hashingRelayLimit = time.Hour
)

type endpoint struct {
	method     string
	path       string
	relayLimit time.Duration
	changes    bool
	perform    func(component *Component, ctx context.Context, request siteapi.VLLMConversionRequest) (any, error)
}

var endpoints = []endpoint{
	{method: http.MethodPost, path: "/preview", relayLimit: quickRelayLimit, perform: (*Component).preview},
	{method: http.MethodPost, path: "/drafts", relayLimit: fetchRelayLimit, perform: (*Component).startDraft},
	{method: http.MethodPost, path: "/apply", relayLimit: hashingRelayLimit, changes: true, perform: (*Component).apply},
	{method: http.MethodGet, path: "/waiting", relayLimit: quickRelayLimit, perform: (*Component).listWaiting},
	{method: http.MethodPost, path: "/waiting/cancel", relayLimit: quickRelayLimit, perform: (*Component).cancelWaiting},
}

func (component *Component) Routes() []routing.Route {
	var site, node []routing.Route
	for _, endpoint := range endpoints {
		site = append(site, routing.Exact(endpoint.method, SitePath+endpoint.path, func(w http.ResponseWriter, r *http.Request) { component.serveSite(w, r, endpoint) }))
		node = append(node, routing.Exact(endpoint.method, NodePath+endpoint.path, func(w http.ResponseWriter, r *http.Request) { component.serveNode(w, r, endpoint) }))
	}
	site = append(site, routing.Route{Method: http.MethodPut, Path: SitePath + uploadPath, StreamsBody: true, Handler: component.serveSiteUpload})
	node = append(node, routing.Route{Method: http.MethodPut, Path: NodePath + uploadPath, StreamsBody: true, Handler: component.serveNodeUpload})
	return append(site, routing.ClusterOnly(node)...)
}
