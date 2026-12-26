package backendruntimes

import (
	"context"
	"fmt"
	"net/http"

	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/openai"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/transportbody"
)

type uploadRefusal struct {
	problem problem
	message string
}

func (refusal uploadRefusal) write(w http.ResponseWriter) {
	refusal.problem.write(w, refusal.message)
}

func (limits uploadLimits) refusalOf(r *http.Request) *uploadRefusal {
	switch {
	case r.ContentLength < 0:
		return &uploadRefusal{uploadWithoutSize, "an upload needs a Content-Length header"}
	case r.ContentLength == 0:
		return &uploadRefusal{invalidRequest, "the uploaded file is empty"}
	case r.ContentLength > limits.largestBytes:
		return &uploadRefusal{uploadTooLarge, fmt.Sprintf("an uploaded file must not be larger than %d GiB", limits.largestBytes>>30)}
	default:
		return nil
	}
}

func (component *Component) upload(w http.ResponseWriter, r *http.Request, target target) {
	if refused := component.uploads.refusalOf(r); refused != nil {
		refused.write(w)
		return
	}
	content := transportbody.NewArrivingBody(w, r.Body, component.uploads.longestPause)
	defer content.Close()
	query := r.URL.Query()
	operation, err := component.management.InstallUpload(backendmanagement.UploadRequest{
		BackendID: target.backendID,
		FileName:  query.Get("filename"),
		Label:     query.Get("label"),
		SHA256:    query.Get("sha256"),
		SizeBytes: r.ContentLength,
		Content:   content,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	stopWatchingDrain := context.AfterFunc(component.untilDrain, func() { _ = operation.Cancel() })
	defer stopWatchingDrain()
	if err := operation.AwaitReceivedFiles(); err != nil {
		component.writeUploadError(w, err)
		return
	}
	progress := operation.Progress()
	openai.WriteJSON(w, http.StatusAccepted, siteapi.BackendUploadResponse{
		Operation: operationView(progress),
		SHA256:    progress.ReceivedFiles[0].SHA256,
	})
}

func (component *Component) writeUploadError(w http.ResponseWriter, err error) {
	if component.untilDrain.Err() != nil {
		err = backendmanagement.ErrClosing
	}
	writeError(w, err)
}
