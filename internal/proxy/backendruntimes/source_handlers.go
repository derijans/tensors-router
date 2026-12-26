package backendruntimes

import (
	"net/http"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/openai"
	"tensors-router/internal/siteapi"
)

const longestCheckIntervalHours = 24 * 365

func (component *Component) showReleases(w http.ResponseWriter, r *http.Request, target target) {
	choices, err := component.management.Releases(r.Context(), target.backendID)
	if err != nil {
		writeSourceError(w, err)
		return
	}
	openai.WriteJSON(w, http.StatusOK, releasesView(choices))
}

func (component *Component) changeSource(w http.ResponseWriter, r *http.Request, target target) {
	var request siteapi.BackendSourceRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	if request.CheckIntervalHours < 0 || request.CheckIntervalHours > longestCheckIntervalHours {
		invalidRequest.write(w, "check_interval_hours must be between 1 and 8760, or 0 for the default")
		return
	}
	source, err := component.management.SetSource(r.Context(), backendinventory.Source{
		BackendID:          target.backendID,
		Kind:               backendinventory.SourceKind(request.Kind),
		RepositoryURL:      request.RepositoryURL,
		AssetPattern:       request.AssetPattern,
		IncludePrereleases: request.IncludePrereleases,
		LinkURL:            request.LinkURL,
		LinkSHA256:         request.LinkSHA256,
		CheckInterval:      time.Duration(request.CheckIntervalHours) * time.Hour,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	openai.WriteJSON(w, http.StatusOK, siteapi.BackendSourceResponse{Source: sourceView(source)})
}

func (component *Component) checkForUpdate(w http.ResponseWriter, r *http.Request, target target) {
	status, err := component.management.CheckForUpdate(r.Context(), target.backendID)
	if err != nil {
		writeSourceError(w, err)
		return
	}
	openai.WriteJSON(w, http.StatusOK, siteapi.BackendUpdateResponse{Update: updateView(status)})
}
