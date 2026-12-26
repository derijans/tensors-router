package backendruntimes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

var errSeveralJSONValues = errors.New("the request body must contain one JSON object")

func decodeRequest(w http.ResponseWriter, r *http.Request, request any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(request)
	if err == nil && !errors.Is(decoder.Decode(&struct{}{}), io.EOF) {
		err = errSeveralJSONValues
	}
	if err != nil {
		invalidRequest.write(w, "the request body cannot be used: "+err.Error())
		return false
	}
	return true
}
