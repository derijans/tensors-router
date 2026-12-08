package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"tensors-router/internal/openai"
	"tensors-router/internal/transportbody"
)

var errSDServerModelSelection = errors.New("stable-diffusion.cpp model selection objects are not supported; select the image model with a model id string, the X-Tensors-Model header or the model query parameter")

var sdServerJobModelDrop = map[string]bool{transportbody.PathModel: true}

func sdServerJobBody(path string, backendMode string, body []byte) ([]byte, error) {
	if !sdServerDropsJobModel(path, backendMode) {
		return body, nil
	}
	isString, present := rootModelKind(body)
	if !present {
		return body, nil
	}
	if !isString {
		return nil, errSDServerModelSelection
	}
	return transportbody.RewriteJSON(body, transportbody.JSONRewrite{DropRootFields: sdServerJobModelDrop})
}

func sdServerDropsJobModel(path string, backendMode string) bool {
	return backendMode == BackendModeLlamaSDCPP && isSdcppJobSubmissionPath(path)
}

func rootModelKind(body []byte) (isString bool, present bool) {
	var root map[string]json.RawMessage
	if json.Unmarshal(body, &root) != nil {
		return false, false
	}
	model, present := root[transportbody.PathModel]
	if !present {
		return false, false
	}
	var text string
	return json.Unmarshal(model, &text) == nil, true
}

func sdServerJobRefusal(err error) *http.Response {
	body, _ := json.Marshal(openai.ErrorBody{Error: openai.ErrorDetail{Message: err.Error(), Type: "invalid_request_error"}})
	header := http.Header{}
	header.Set(headerContentType, mediaTypeJSON)
	return &http.Response{
		StatusCode:    http.StatusBadRequest,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func webUIRequestBody(original *http.Request, definition webUIDefinition, strippedPath string) ([]byte, error) {
	body, err := readProxyRequestBody(original)
	if err != nil || definition.kind != "sdcpp" {
		return body, err
	}
	return sdServerJobBody(strippedPath, BackendModeLlamaSDCPP, body)
}
