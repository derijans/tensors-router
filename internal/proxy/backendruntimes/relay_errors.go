package backendruntimes

import (
	"errors"
	"net/http"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/transportbody"
)

const (
	unknownRouteType    = "not_found"
	oldBodyLimitType    = "request_too_large"
	updateNodeFirst     = "the router on this node is too old to manage its backends; update it first"
	checkClusterToken   = "the node did not accept the cluster token of this router"
	unspecificNodeError = "node_error"
)

func writeRelayError(w http.ResponseWriter, err error) {
	var remote *cluster.RemoteError
	if !errors.As(err, &remote) {
		problemOf(err, nodeUnreachable).write(w, "the node request failed: "+err.Error())
		return
	}
	switch {
	case remote.StatusCode == http.StatusNotFound && remote.Type == unknownRouteType:
		nodeTooOld.write(w, updateNodeFirst)
	case remote.StatusCode == http.StatusUnauthorized:
		nodeRefusedMaster.write(w, checkClusterToken)
	default:
		writeRemoteError(w, remote)
	}
}

func writeUploadRelayError(w http.ResponseWriter, err error) {
	if errors.Is(err, transportbody.ErrBodyStalled) {
		uploadStalled.write(w, transportbody.ErrBodyStalled.Error())
		return
	}
	var remote *cluster.RemoteError
	if errors.As(err, &remote) && remote.StatusCode == http.StatusRequestEntityTooLarge && remote.Type == oldBodyLimitType {
		nodeTooOld.write(w, updateNodeFirst)
		return
	}
	writeRelayError(w, err)
}

func writeRemoteError(w http.ResponseWriter, remote *cluster.RemoteError) {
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
