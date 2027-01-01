package vllminstall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/proxy/adminaccess"
	"tensors-router/internal/proxy/noderelay"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

const invalidRequest = "invalid_request_error"

func (component *Component) serveSite(w http.ResponseWriter, r *http.Request, endpoint endpoint) {
	if !component.deps.SiteControlAllowed() {
		openai.WriteEndpointNotFound(w)
		return
	}
	if endpoint.needsAdmin && !adminaccess.Admit(w, r, component.deps.AdminTokenExists) {
		return
	}
	request, err := requestOf(r)
	if err != nil {
		openai.WriteError(w, http.StatusBadRequest, invalidRequest, err.Error())
		return
	}
	if request.NodeID == component.deps.NodeID() {
		component.serveHere(w, r, endpoint, request)
		return
	}
	component.relay(w, r, endpoint, request)
}

func (component *Component) serveNode(w http.ResponseWriter, r *http.Request, endpoint endpoint) {
	if !component.deps.ManagedByMaster() {
		openai.WriteEndpointNotFound(w)
		return
	}
	request, err := requestOf(r)
	if err == nil && request.NodeID != component.deps.NodeID() {
		err = errors.New("node_id does not match this node")
	}
	if err != nil {
		openai.WriteError(w, http.StatusBadRequest, invalidRequest, err.Error())
		return
	}
	component.serveHere(w, r, endpoint, request)
}

func (component *Component) serveHere(w http.ResponseWriter, r *http.Request, endpoint endpoint, request siteapi.BackendInitializationRequest) {
	if component.vllm == nil {
		openai.WriteError(w, http.StatusServiceUnavailable, "backend_not_initialized", errCompanionUnavailable.Error())
		return
	}
	result, err := endpoint.perform(component, r.Context(), request)
	switch {
	case errors.Is(err, vllm.ErrCompanionTooOld):
		openai.WriteError(w, http.StatusNotImplemented, "companion_update_required", err.Error())
	case err != nil:
		openai.WriteError(w, http.StatusBadGateway, "backend_initialization_error", err.Error())
	default:
		openai.WriteJSON(w, endpoint.status, result)
	}
}

func (component *Component) relay(w http.ResponseWriter, r *http.Request, endpoint endpoint, request siteapi.BackendInitializationRequest) {
	nodeURL, known := component.deps.RemoteNodeURL(request.NodeID)
	if !known {
		openai.WriteError(w, http.StatusNotFound, "node_not_found", fmt.Sprintf("unknown node %q", request.NodeID))
		return
	}
	path, body := NodePath+endpoint.path, []byte(nil)
	if endpoint.method == http.MethodGet {
		path += "?" + url.Values{"node_id": {request.NodeID}, "backend_id": {request.BackendID}}.Encode()
	} else {
		body, _ = json.Marshal(request)
	}
	ctx, cancel := context.WithTimeout(r.Context(), relayLimit)
	defer cancel()
	response, err := component.deps.ClusterClient().ExchangeWithin(ctx, endpoint.method, nodeURL, path, body)
	var remote *cluster.RemoteError
	switch {
	case errors.As(err, &remote):
		noderelay.WriteRemoteError(w, remote)
	case err != nil:
		component.logger.Printf("vLLM install request to node %q failed: %v", request.NodeID, err)
		openai.WriteError(w, http.StatusBadGateway, "node_unreachable", fmt.Sprintf("node %q did not answer", request.NodeID))
	default:
		noderelay.WriteResponse(w, response)
	}
}
