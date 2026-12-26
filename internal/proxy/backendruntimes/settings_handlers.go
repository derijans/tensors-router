package backendruntimes

import (
	"context"
	"fmt"
	"net/http"

	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/openai"
	"tensors-router/internal/siteapi"
)

const (
	actionEnable      = "enable"
	actionDisable     = "disable"
	actionImportAgain = "import_again"
)

type configFileError struct {
	cause error
}

func (err *configFileError) Error() string {
	return fmt.Sprintf("config.yaml cannot be read: %v", err.cause)
}

func (component *Component) changeManagement(w http.ResponseWriter, r *http.Request, _ target) {
	var request siteapi.BackendManagementRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	var outcome backendsettings.Outcome
	var err error
	switch request.Action {
	case actionEnable:
		outcome, err = component.management.Enable(r.Context())
	case actionDisable:
		outcome, err = component.management.Disable(r.Context())
	case actionImportAgain:
		outcome, err = component.importAgain(r.Context())
	default:
		invalidRequest.write(w, "action must be enable, disable or import_again")
		return
	}
	component.logger.Printf("backend management change finished action=%s error=%v", request.Action, err)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	openai.WriteJSON(w, http.StatusOK, siteapi.BackendManagementResponse{
		Management: component.managementView(), NotImported: listed(outcome.NotImported),
	})
}

func (component *Component) importAgain(ctx context.Context) (backendsettings.Outcome, error) {
	file, err := component.readConfigFile()
	if err != nil {
		return backendsettings.Outcome{}, &configFileError{cause: err}
	}
	return component.management.ImportAgain(ctx, file)
}

func (component *Component) changeSettings(w http.ResponseWriter, r *http.Request, _ target) {
	var request siteapi.BackendSettingsRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	result, err := component.management.ChangeSettings(r.Context(), backendmanagement.SettingsRequest{Values: request.Values, ApplyNow: request.ApplyNow})
	if err != nil {
		writeError(w, err)
		return
	}
	response := siteapi.BackendSettingsResponse{Management: component.managementView(), Operations: []siteapi.BackendOperation{}}
	for _, operation := range result.Operations {
		response.Operations = append(response.Operations, operationView(operation.Progress()))
	}
	status := http.StatusOK
	if len(response.Operations) > 0 {
		status = http.StatusAccepted
	}
	openai.WriteJSON(w, status, response)
}

func writeManagementError(w http.ResponseWriter, err error) {
	if unreadable, ok := err.(*configFileError); ok {
		configFileInvalid.write(w, unreadable.Error())
		return
	}
	writeError(w, err)
}
