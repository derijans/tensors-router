package backendruntimes

import (
	"errors"
	"net/http"

	"tensors-router/internal/cluster"
	"tensors-router/internal/proxy/noderelay"
	"tensors-router/internal/transportbody"
)

const oldBodyLimitType = "request_too_large"

func writeRelayError(w http.ResponseWriter, err error) {
	var remote *cluster.RemoteError
	if !errors.As(err, &remote) {
		problemOf(err, nodeUnreachable).write(w, "the node request failed: "+err.Error())
		return
	}
	noderelay.WriteRemoteError(w, remote)
}

func writeUploadRelayError(w http.ResponseWriter, err error) {
	if errors.Is(err, transportbody.ErrBodyStalled) {
		uploadStalled.write(w, transportbody.ErrBodyStalled.Error())
		return
	}
	var remote *cluster.RemoteError
	if errors.As(err, &remote) && remote.StatusCode == http.StatusRequestEntityTooLarge && remote.Type == oldBodyLimitType {
		noderelay.WriteNodeTooOld(w)
		return
	}
	writeRelayError(w, err)
}
