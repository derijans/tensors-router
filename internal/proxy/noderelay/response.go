package noderelay

import (
	"net/http"

	"tensors-router/internal/cluster"
)

func WriteResponse(w http.ResponseWriter, response cluster.RawResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(response.Body)
}
