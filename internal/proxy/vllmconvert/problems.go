package vllmconvert

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"tensors-router/internal/downloader"
	"tensors-router/internal/openai"
	"tensors-router/internal/transportbody"
	"tensors-router/internal/vllmconversion"
	"tensors-router/internal/vllmmodelfiles"
)

const invalidRequest = "invalid_request_error"

type requestProblem struct {
	status  int
	code    string
	message string
}

func (problem requestProblem) Error() string {
	return problem.message
}

func invalid(format string, values ...any) error {
	return requestProblem{http.StatusBadRequest, invalidRequest, fmt.Sprintf(format, values...)}
}

func conflict(code string, message string) error {
	return requestProblem{http.StatusConflict, code, message}
}

func messagesOf(problems []vllmconversion.Problem) string {
	messages := make([]string, 0, len(problems))
	for _, problem := range problems {
		messages = append(messages, problem.Message)
	}
	return strings.Join(messages, "; ")
}

func writeProblem(w http.ResponseWriter, err error) {
	var problem requestProblem
	var refusedFile vllmmodelfiles.RefusedFileError
	switch {
	case errors.As(err, &problem):
	case errors.As(err, &refusedFile):
		problem = requestProblem{http.StatusBadRequest, "file_refused", refusedFile.Error()}
	case errors.Is(err, vllmmodelfiles.ErrUnknownDraft):
		problem = requestProblem{http.StatusNotFound, "draft_not_found", err.Error()}
	case errors.Is(err, ErrConfigNotFound):
		problem = requestProblem{http.StatusNotFound, "config_not_found", err.Error()}
	case errors.Is(err, errNoVLLM):
		problem = requestProblem{http.StatusServiceUnavailable, "backend_not_initialized", err.Error()}
	case errors.Is(err, transportbody.ErrBodyStalled):
		problem = requestProblem{http.StatusRequestTimeout, "upload_stalled", err.Error()}
	default:
		problem = downloaderProblem(err)
	}
	openai.WriteError(w, problem.status, problem.code, problem.message)
}

func downloaderProblem(err error) requestProblem {
	switch downloader.ErrorCodeOf(err) {
	case downloader.ErrorDenied:
		return requestProblem{http.StatusForbidden, "hugging_face_denied", err.Error()}
	case downloader.ErrorNotFound:
		return requestProblem{http.StatusNotFound, "repository_not_found", err.Error()}
	case downloader.ErrorRateLimited:
		return requestProblem{http.StatusTooManyRequests, "rate_limited", err.Error()}
	default:
		return requestProblem{http.StatusBadGateway, "conversion_failed", err.Error()}
	}
}
