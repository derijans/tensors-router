package vllmconvert

import (
	"fmt"
	"net/http"
	"net/url"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/proxy/noderelay"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/transportbody"
	"tensors-router/internal/vllmmodelfiles"
)

type uploadTarget struct {
	nodeID  string
	draftID string
	name    string
}

func uploadTargetOf(r *http.Request) (uploadTarget, error) {
	query := r.URL.Query()
	target := uploadTarget{nodeID: query.Get("node_id"), draftID: query.Get("draft_id"), name: query.Get("name")}
	switch {
	case target.nodeID == "" || target.draftID == "" || target.name == "":
		return target, invalid("node_id, draft_id and name are required")
	case r.ContentLength < 0:
		return target, requestProblem{http.StatusLengthRequired, "upload_size_required", "an upload needs a Content-Length header"}
	case r.ContentLength > vllmmodelfiles.MaximumFileBytes:
		return target, requestProblem{http.StatusRequestEntityTooLarge, "upload_too_large", fmt.Sprintf("a file must not be larger than %d MiB", vllmmodelfiles.MaximumFileBytes>>20)}
	}
	return target, nil
}

func (target uploadTarget) query() string {
	return "?" + url.Values{"node_id": {target.nodeID}, "draft_id": {target.draftID}, "name": {target.name}}.Encode()
}

func (component *Component) serveSiteUpload(w http.ResponseWriter, r *http.Request) {
	if !component.deps.SiteControlAllowed() {
		openai.WriteEndpointNotFound(w)
		return
	}
	target, err := uploadTargetOf(r)
	switch {
	case err != nil:
		writeProblem(w, err)
	case target.nodeID == component.deps.NodeID():
		component.receiveFile(w, r, target)
	default:
		component.relayFile(w, r, target)
	}
}

func (component *Component) serveNodeUpload(w http.ResponseWriter, r *http.Request) {
	if !component.deps.ManagedByMaster() {
		openai.WriteEndpointNotFound(w)
		return
	}
	target, err := uploadTargetOf(r)
	if err == nil && target.nodeID != component.deps.NodeID() {
		err = invalid("node_id does not match this node")
	}
	if err != nil {
		writeProblem(w, err)
		return
	}
	component.receiveFile(w, r, target)
}

func (component *Component) receiveFile(w http.ResponseWriter, r *http.Request, target uploadTarget) {
	content := transportbody.NewArrivingBody(w, r.Body, transportbody.LongestUploadPause)
	defer content.Close()
	draft, err := component.draft(target.draftID)
	if err == nil {
		err = draft.Add(target.name, content)
	}
	if err != nil {
		writeProblem(w, err)
		return
	}
	view, err := draftView(draft)
	if err != nil {
		writeProblem(w, err)
		return
	}
	openai.WriteJSON(w, http.StatusOK, view)
}

func (component *Component) relayFile(w http.ResponseWriter, r *http.Request, target uploadTarget) {
	nodeURL, known := component.deps.RemoteNodeURL(target.nodeID)
	if !known {
		openai.WriteError(w, http.StatusNotFound, "node_not_found", fmt.Sprintf("unknown node %q", target.nodeID))
		return
	}
	content := transportbody.NewArrivingBody(w, r.Body, transportbody.LongestUploadPause)
	defer content.Close()
	ctx, cancel := content.ForwardingContext(r.Context())
	defer cancel(nil)
	response, err := component.deps.ClusterClient().SendStream(ctx, http.MethodPut, nodeURL, NodePath+uploadPath+target.query(), cluster.StreamedBody{Content: content, SizeBytes: r.ContentLength})
	if err != nil {
		component.writeRelayError(w, target.nodeID, err)
		return
	}
	noderelay.WriteResponse(w, response)
}

func (component *Component) draft(id string) (*vllmmodelfiles.Draft, error) {
	store, err := component.modelFiles()
	if err != nil {
		return nil, err
	}
	return store.Draft(id)
}

func draftView(draft *vllmmodelfiles.Draft) (siteapi.VLLMConversionDraft, error) {
	files, err := draft.Files()
	return siteapi.VLLMConversionDraft{ID: draft.ID, Files: files}, err
}
