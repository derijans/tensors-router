package backendruntimes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/cluster"
	"tensors-router/internal/transportbody"
)

const encryptedConnectionField = "connection_encrypted"

func (component *Component) relay(w http.ResponseWriter, r *http.Request, endpoint endpoint, target target, nodeID string) {
	nodeURL, known := component.deps.RemoteNodeURL(nodeID)
	if !known {
		nodeNotFound.write(w, fmt.Sprintf("unknown node %q", nodeID))
		return
	}
	if endpoint.needsAdmin && component.deps.Draining() {
		writeError(w, backendmanagement.ErrClosing)
		return
	}
	path := NodePath + endpoint.pathOf(target) + endpoint.forwardedQuery(r)
	if endpoint.streamsBody {
		component.relayUpload(w, r, nodeURL, path)
		return
	}
	requestJSON, err := io.ReadAll(r.Body)
	if err != nil {
		invalidRequest.write(w, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), endpoint.relayLimit())
	defer cancel()
	response, err := component.deps.ClusterClient().ExchangeWithin(ctx, endpoint.method, nodeURL, path, bodyOrNone(requestJSON))
	if err == nil && endpoint.showsNode() {
		response.Body, err = withConnectionEncryption(response.Body, nodeURL)
	}
	if err != nil {
		writeRelayError(w, err)
		return
	}
	writeRelayed(w, response)
}

func (component *Component) relayUpload(w http.ResponseWriter, r *http.Request, nodeURL string, path string) {
	if refused := component.uploads.refusalOf(r); refused != nil {
		refused.write(w)
		return
	}
	content := transportbody.NewArrivingBody(w, r.Body, component.uploads.longestPause)
	defer content.Close()
	ctx, cancel := content.ForwardingContext(r.Context())
	defer cancel(nil)
	stopWatchingDrain := context.AfterFunc(component.untilDrain, func() { cancel(backendmanagement.ErrClosing) })
	defer stopWatchingDrain()
	response, err := component.deps.ClusterClient().SendStream(ctx, http.MethodPut, nodeURL, path, cluster.StreamedBody{Content: content, SizeBytes: r.ContentLength})
	if component.untilDrain.Err() != nil && err != nil {
		err = backendmanagement.ErrClosing
	}
	if err != nil {
		writeUploadRelayError(w, err)
		return
	}
	writeRelayed(w, response)
}

func (endpoint endpoint) showsNode() bool {
	return endpoint.pattern == ""
}

func (endpoint endpoint) forwardedQuery(r *http.Request) string {
	forwarded := url.Values{}
	requested := r.URL.Query()
	for _, key := range endpoint.query {
		if requested.Has(key) {
			forwarded.Set(key, requested.Get(key))
		}
	}
	if len(forwarded) == 0 {
		return ""
	}
	return "?" + forwarded.Encode()
}

func bodyOrNone(content []byte) []byte {
	if len(content) == 0 {
		return nil
	}
	return content
}

func withConnectionEncryption(body []byte, nodeURL string) ([]byte, error) {
	view := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &view); err != nil {
		return nil, fmt.Errorf("the node sent an unreadable answer: %w", err)
	}
	view[encryptedConnectionField], _ = json.Marshal(strings.HasPrefix(strings.ToLower(nodeURL), "https://"))
	return json.Marshal(view)
}

func writeRelayed(w http.ResponseWriter, response cluster.RawResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(response.Body)
}
