package backendruntimes

import (
	"errors"
	"net/http"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/openai"
	"tensors-router/internal/transportbody"
)

type problem struct {
	status    int
	errorType string
}

var (
	invalidRequest    = problem{http.StatusBadRequest, "invalid_request_error"}
	routerDraining    = problem{http.StatusServiceUnavailable, "router_draining"}
	internalFailure   = problem{http.StatusInternalServerError, "server_error"}
	sourceUnavailable = problem{http.StatusBadGateway, "backend_source_unavailable"}
	installationInUse = problem{http.StatusConflict, "backend_installation_in_use"}
	uploadTooLarge    = problem{http.StatusRequestEntityTooLarge, "upload_too_large"}
	uploadWithoutSize = problem{http.StatusLengthRequired, "upload_size_required"}
	uploadStalled     = problem{http.StatusRequestTimeout, "upload_stalled"}
	configFileInvalid = problem{http.StatusConflict, "config_file_invalid"}
	nodeNotFound      = problem{http.StatusNotFound, "node_not_found"}
	nodeUnreachable   = problem{http.StatusBadGateway, "node_unreachable"}
	nodeRefusedMaster = problem{http.StatusBadGateway, "node_refused_cluster_token"}
	nodeTooOld        = problem{http.StatusNotImplemented, "node_update_required"}
)

var problemsByCause = []struct {
	cause   error
	problem problem
}{
	{backendsettings.ErrLocked, problem{http.StatusConflict, "backend_management_locked"}},
	{backendsettings.ErrDisabled, problem{http.StatusConflict, "backend_management_disabled"}},
	{backendmanagement.ErrOperationActive, problem{http.StatusConflict, "backend_operation_active"}},
	{backendmanagement.ErrNotCancellable, problem{http.StatusConflict, "backend_operation_not_cancellable"}},
	{backendmanagement.ErrCancelled, problem{http.StatusConflict, "backend_operation_cancelled"}},
	{backendmanagement.ErrClosing, routerDraining},
	{backendmanagement.ErrStarting, problem{http.StatusServiceUnavailable, "router_starting"}},
	{backendmanagement.ErrInstallationActive, installationInUse},
	{backendmanagement.ErrInstallationInUse, installationInUse},
	{backendmanagement.ErrNotManaged, problem{http.StatusConflict, "backend_installation_not_managed"}},
	{backendmanagement.ErrFilesDeleted, problem{http.StatusConflict, "backend_files_deleted"}},
	{backendmanagement.ErrSourceChanged, problem{http.StatusConflict, "backend_source_changed"}},
	{backendinventory.ErrUnknownInstallation, problem{http.StatusNotFound, "backend_installation_not_found"}},
	{backendrelease.ErrUnsignedNotAccepted, problem{http.StatusConflict, "unsigned_build_not_confirmed"}},
	{backendmanagement.ErrUncheckedNotAccepted, problem{http.StatusConflict, "unchecked_file_not_confirmed"}},
	{backendrelease.ErrReleaseGone, problem{http.StatusConflict, "backend_release_gone"}},
	{transportbody.ErrBodyStalled, uploadStalled},
}

func problemOf(err error, otherwise problem) problem {
	for _, known := range problemsByCause {
		if errors.Is(err, known.cause) {
			return known.problem
		}
	}
	var (
		request     *backendmanagement.InvalidRequestError
		settings    *backendsettings.InvalidSettingsError
		file        *backendmanagement.UnexpectedFileError
		space       *backendinventory.NotEnoughSpaceError
		tooSoon     *backendmanagement.CheckTooSoonError
		rateLimited *backendrelease.RateLimitError
	)
	switch {
	case errors.As(err, &request), errors.As(err, &settings):
		return invalidRequest
	case errors.As(err, &file):
		return problem{http.StatusUnprocessableEntity, "backend_file_mismatch"}
	case errors.As(err, &space):
		return problem{http.StatusInsufficientStorage, "not_enough_space"}
	case errors.As(err, &tooSoon):
		return problem{http.StatusTooManyRequests, "backend_check_too_soon"}
	case errors.As(err, &rateLimited):
		return problem{http.StatusTooManyRequests, "github_rate_limit"}
	default:
		return otherwise
	}
}

func (problem problem) write(w http.ResponseWriter, message string) {
	openai.WriteError(w, problem.status, problem.errorType, message)
}

func writeError(w http.ResponseWriter, err error) {
	problemOf(err, internalFailure).write(w, err.Error())
}

func writeSourceError(w http.ResponseWriter, err error) {
	problemOf(err, sourceUnavailable).write(w, err.Error())
}
