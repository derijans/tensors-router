package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"tensors-router/internal/transportbody"
)

func (service *Service) forwardKoboldJobAlias(w http.ResponseWriter, r *http.Request, body []byte, target sdcppJobTarget) {
	job := target.backendJob
	if r.Method != http.MethodGet || r.URL.Path != sdcppJobPath(job.alias) {
		writeKoboldJobNotFound(w)
		return
	}
	service.writeTrackedSdcppJob(w, requestForBackendJob(r, job.id), body, target, job.verifiedPoll)
}

func requestForBackendJob(r *http.Request, backendJobID string) *http.Request {
	backendRequest := r.Clone(r.Context())
	backendRequest.URL.Path = sdcppJobPath(backendJobID)
	backendRequest.URL.RawPath = ""
	return backendRequest
}

func (job sdcppBackendJob) verifiedPoll(response *http.Response) (*http.Response, bool) {
	if response == nil || response.Body == nil || response.StatusCode < 200 || response.StatusCode >= 300 {
		return response, true
	}
	if !isJSONResponse(response.Header) {
		return response, false
	}
	var prefix bytes.Buffer
	created, found := rootJSONNumber(io.TeeReader(io.LimitReader(response.Body, koboldJobCreatedPrefixLimit), &prefix), "created")
	if !found || created != job.created {
		return response, false
	}
	replayed := replayReadCloser{Reader: io.MultiReader(&prefix, response.Body), closer: response.Body}
	response.Body = transportbody.NewJSONTransformReadCloser(replayed, transportbody.JSONRewrite{Replacements: map[string]transportbody.StringReplacement{
		"id": {From: job.id, To: job.alias},
	}})
	response.ContentLength = -1
	response.Header.Del(headerContentLength)
	return response, true
}

func rootJSONNumber(reader io.Reader, key string) (string, bool) {
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return "", false
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return "", false
		}
		if name, _ := token.(string); name == key {
			var value json.Number
			if decoder.Decode(&value) != nil {
				return "", false
			}
			return strings.TrimSpace(value.String()), true
		}
		var skipped json.RawMessage
		if decoder.Decode(&skipped) != nil {
			return "", false
		}
	}
	return "", false
}
