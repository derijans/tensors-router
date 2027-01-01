package vllminstall

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

var safeProfileID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func requestOf(r *http.Request) (siteapi.BackendInitializationRequest, error) {
	request, err := readRequest(r)
	if err != nil {
		return siteapi.BackendInitializationRequest{}, err
	}
	request.NodeID = strings.TrimSpace(request.NodeID)
	request.BackendID = strings.TrimSpace(request.BackendID)
	request.Profile = strings.TrimSpace(request.Profile)
	switch {
	case request.NodeID == "" || request.BackendID == "":
		err = errors.New("node_id and backend_id are required")
	case request.BackendID != vllm.BackendID:
		err = errors.New("backend_id must be vllm")
	case request.Profile != "" && !safeProfileID.MatchString(request.Profile):
		err = errors.New("profile is invalid")
	}
	return request, err
}

func readRequest(r *http.Request) (siteapi.BackendInitializationRequest, error) {
	if r.Method == http.MethodGet {
		query := r.URL.Query()
		return siteapi.BackendInitializationRequest{NodeID: query.Get("node_id"), BackendID: query.Get("backend_id")}, nil
	}
	var request siteapi.BackendInitializationRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return request, errors.New("request body must contain one JSON object")
	}
	return request, nil
}
