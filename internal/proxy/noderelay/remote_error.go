package noderelay

import (
	"net/http"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
)

const (
	unknownRouteType    = "not_found"
	updateNodeFirst     = "the router on this node is too old to manage its backends; update it first"
	checkClusterToken   = "the node did not accept the cluster token of this router"
	unspecificNodeError = "node_error"
)

func WriteRemoteError(w http.ResponseWriter, remote *cluster.RemoteError) {
	switch {
	case remote.StatusCode == http.StatusNotFound && remote.Type == unknownRouteType:
		WriteNodeTooOld(w)
	case remote.StatusCode == http.StatusUnauthorized:
		openai.WriteError(w, http.StatusBadGateway, "node_refused_cluster_token", checkClusterToken)
	default:
		passOn(w, remote)
	}
}

func WriteNodeTooOld(w http.ResponseWriter) {
	openai.WriteError(w, http.StatusNotImplemented, "node_update_required", updateNodeFirst)
}

func passOn(w http.ResponseWriter, remote *cluster.RemoteError) {
	status, errorType, message := remote.StatusCode, remote.Type, remote.Message
	if status < http.StatusBadRequest || status > 599 {
		status = http.StatusBadGateway
	}
	if errorType == "" {
		errorType = unspecificNodeError
	}
	if message == "" {
		message = remote.Error()
	}
	openai.WriteError(w, status, errorType, message)
}
