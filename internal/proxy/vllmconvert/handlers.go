package vllmconvert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/proxy/noderelay"
	"tensors-router/internal/siteapi"
)

func (component *Component) serveSite(w http.ResponseWriter, r *http.Request, endpoint endpoint) {
	if !component.deps.SiteControlAllowed() {
		openai.WriteEndpointNotFound(w)
		return
	}
	request, err := requestOf(r)
	if err != nil {
		writeProblem(w, err)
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
		err = invalid("node_id does not match this node")
	}
	if err != nil {
		writeProblem(w, err)
		return
	}
	component.serveHere(w, r, endpoint, request)
}

func (component *Component) serveHere(w http.ResponseWriter, r *http.Request, endpoint endpoint, request siteapi.VLLMConversionRequest) {
	result, err := endpoint.perform(component, r.Context(), request)
	if err != nil {
		component.logger.Printf("vLLM conversion request failed path=%q config=%q error=%v", endpoint.path, request.Config, err)
		writeProblem(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	openai.WriteJSON(w, http.StatusOK, result)
}

func (component *Component) relay(w http.ResponseWriter, r *http.Request, endpoint endpoint, request siteapi.VLLMConversionRequest) {
	nodeURL, known := component.deps.RemoteNodeURL(request.NodeID)
	if !known {
		openai.WriteError(w, http.StatusNotFound, "node_not_found", fmt.Sprintf("unknown node %q", request.NodeID))
		return
	}
	path, body := NodePath+endpoint.path, []byte(nil)
	if endpoint.method == http.MethodGet {
		path += "?" + url.Values{"node_id": {request.NodeID}}.Encode()
	} else {
		body, _ = json.Marshal(request)
	}
	ctx, cancel := context.WithTimeout(r.Context(), endpoint.relayLimit)
	defer cancel()
	response, err := component.deps.ClusterClient().ExchangeWithin(ctx, endpoint.method, nodeURL, path, body)
	if err != nil {
		component.writeRelayError(w, request.NodeID, err)
		return
	}
	if endpoint.changes {
		if err := component.deps.RemoteConfigCreated(r.Context(), nodeURL); err != nil {
			component.logger.Printf("model list of node %q could not be refreshed after a conversion: %v", request.NodeID, err)
		}
	}
	noderelay.WriteResponse(w, response)
}

func (component *Component) writeRelayError(w http.ResponseWriter, nodeID string, err error) {
	var remote *cluster.RemoteError
	if errors.As(err, &remote) {
		noderelay.WriteRemoteError(w, remote)
		return
	}
	component.logger.Printf("vLLM conversion request to node %q failed: %v", nodeID, err)
	openai.WriteError(w, http.StatusBadGateway, "node_unreachable", fmt.Sprintf("node %q did not answer", nodeID))
}

func requestOf(r *http.Request) (siteapi.VLLMConversionRequest, error) {
	var request siteapi.VLLMConversionRequest
	if r.Method == http.MethodGet {
		request.NodeID = r.URL.Query().Get("node_id")
	} else {
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			return request, invalid("read the request: %v", err)
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			return request, invalid("the request must contain one JSON object")
		}
	}
	for _, text := range []*string{&request.NodeID, &request.Config, &request.DraftID, &request.Repository, &request.Revision, &request.Token, &request.Name, &request.WaitingID} {
		*text = strings.TrimSpace(*text)
	}
	if request.NodeID == "" {
		return request, invalid("node_id is required")
	}
	if request.DraftID != "" && request.Repository != "" {
		return request, invalid("choose either the existing model file or a download, not both")
	}
	return request, nil
}
