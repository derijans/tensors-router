package backendruntimes

import (
	"net/http"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/openai"
	"tensors-router/internal/siteapi"
)

func (component *Component) install(w http.ResponseWriter, r *http.Request, target target) {
	var request siteapi.BackendInstallRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	source, err := component.management.Source(r.Context(), target.backendID)
	if err != nil {
		writeError(w, err)
		return
	}
	var operation *backendmanagement.Operation
	if source.Kind == backendinventory.SourceLink {
		operation, err = component.installLink(r, target, request)
	} else {
		operation, err = component.management.InstallRelease(r.Context(), backendmanagement.ReleaseInstallRequest{
			BackendID: target.backendID,
			Confirmed: backendrelease.ConfirmedBuild{
				ReleaseID: request.ReleaseID, FileName: request.FileName, SHA256: request.SHA256, AcceptUnsigned: request.AcceptUnsigned,
			},
			Activate: request.Activate,
		})
	}
	if err != nil {
		writeSourceError(w, err)
		return
	}
	writeStarted(w, operation)
}

func (component *Component) installLink(r *http.Request, target target, request siteapi.BackendInstallRequest) (*backendmanagement.Operation, error) {
	if request.ReleaseID != "" || request.FileName != "" {
		return nil, backendmanagement.ErrSourceChanged
	}
	confirmed := ""
	if len(request.SHA256) == 1 {
		confirmed = request.SHA256[0]
	}
	return component.management.InstallLink(r.Context(), backendmanagement.LinkInstallRequest{
		BackendID: target.backendID, ConfirmedURL: request.LinkURL, ConfirmedSHA256: confirmed,
		AcceptUnchecked: request.AcceptUnchecked, Activate: request.Activate,
	})
}

func (component *Component) activate(w http.ResponseWriter, r *http.Request, target target) {
	var request siteapi.BackendActivateRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	if !backendinventory.ValidInstallationID(request.InstallationID) {
		invalidRequest.write(w, "installation_id must have 8 hexadecimal characters")
		return
	}
	operation, err := component.management.Activate(r.Context(), target.backendID, request.InstallationID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeStarted(w, operation)
}

func (component *Component) deleteFiles(w http.ResponseWriter, r *http.Request, target target) {
	operation, err := component.management.DeleteFiles(r.Context(), target.backendID, target.installationID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeStarted(w, operation)
}

func (component *Component) cancelOperation(w http.ResponseWriter, _ *http.Request, target target) {
	if err := component.management.CancelOperation(target.backendID); err != nil {
		writeError(w, err)
		return
	}
	progress, _ := component.management.LatestOperation(target.backendID)
	openai.WriteJSON(w, http.StatusAccepted, siteapi.BackendOperationResponse{Operation: operationView(progress)})
}

func writeStarted(w http.ResponseWriter, operation *backendmanagement.Operation) {
	openai.WriteJSON(w, http.StatusAccepted, siteapi.BackendOperationResponse{Operation: operationView(operation.Progress())})
}
