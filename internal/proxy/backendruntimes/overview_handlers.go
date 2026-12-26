package backendruntimes

import (
	"fmt"
	"net/http"
	"strconv"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/openai"
	"tensors-router/internal/siteapi"
)

const (
	usualEventPage   = 50
	largestEventPage = 200
)

func (component *Component) showOverview(w http.ResponseWriter, r *http.Request, _ target) {
	overviews, err := component.management.Overview(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	response := siteapi.BackendRuntimesResponse{
		NodeID:              component.deps.NodeID(),
		ConnectionEncrypted: true,
		Management:          component.managementView(),
		Settings:            settingsView(component.settings.FieldValues()),
		Backends:            make([]siteapi.BackendRuntimeOverview, len(overviews)),
	}
	for index, overview := range overviews {
		response.Backends[index] = backendView(overview)
	}
	openai.WriteJSON(w, http.StatusOK, response)
}

func (component *Component) showEvents(w http.ResponseWriter, r *http.Request, target target) {
	beforeID, beforeErr := numberInQuery(r, "before_id", 0, 0, 1<<62)
	limit, limitErr := numberInQuery(r, "limit", usualEventPage, 1, largestEventPage)
	for _, err := range []error{beforeErr, limitErr} {
		if err != nil {
			invalidRequest.write(w, err.Error())
			return
		}
	}
	events, err := component.management.Events(r.Context(), backendinventory.EventPage{BackendID: target.backendID, BeforeID: beforeID, Limit: int(limit)})
	if err != nil {
		writeError(w, err)
		return
	}
	openai.WriteJSON(w, http.StatusOK, eventsView(events, int(limit)))
}

func numberInQuery(r *http.Request, key string, usual int64, smallest int64, largest int64) (int64, error) {
	text := r.URL.Query().Get(key)
	if text == "" {
		return usual, nil
	}
	number, err := strconv.ParseInt(text, 10, 64)
	if err != nil || number < smallest || number > largest {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", key, smallest, largest)
	}
	return number, nil
}
