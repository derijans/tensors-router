package vllminstall

import (
	"context"
	"net/http"
	"time"

	"tensors-router/internal/proxy/routing"
	"tensors-router/internal/siteapi"
)

const (
	SitePath = "/router/v1/site/nodes/backends"
	NodePath = "/router/v1/node/backends"

	relayLimit = 45 * time.Second
)

type endpoint struct {
	method     string
	path       string
	needsAdmin bool
	status     int
	perform    func(component *Component, ctx context.Context, request siteapi.BackendInitializationRequest) (any, error)
}

var endpoints = []endpoint{
	{method: http.MethodGet, path: "/profiles", status: http.StatusOK, perform: (*Component).profiles},
	{method: http.MethodPost, path: "/init", needsAdmin: true, status: http.StatusAccepted, perform: (*Component).start},
	{method: http.MethodPost, path: "/init/cancel", needsAdmin: true, status: http.StatusOK, perform: (*Component).cancel},
}

func (component *Component) Routes() []routing.Route {
	var site, node []routing.Route
	for _, endpoint := range endpoints {
		site = append(site, routing.Exact(endpoint.method, SitePath+endpoint.path, func(w http.ResponseWriter, r *http.Request) { component.serveSite(w, r, endpoint) }))
		node = append(node, routing.Exact(endpoint.method, NodePath+endpoint.path, func(w http.ResponseWriter, r *http.Request) { component.serveNode(w, r, endpoint) }))
	}
	return append(site, routing.ClusterOnly(node)...)
}
