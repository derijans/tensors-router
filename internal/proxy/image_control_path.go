package proxy

import (
	"net/http"

	"tensors-router/internal/openai"
)

func (service *Service) forwardImageControl(w http.ResponseWriter, r *http.Request, body []byte) {
	runtime, ok := service.activeImageRuntimeHoldingAConfig()
	if !ok {
		openai.WriteJSON(w, http.StatusOK, map[string]string{"status": "unknown"})
		return
	}
	response, err := service.forwardToPath(runtime, r.Context(), r, r.URL.Path, body)
	if err != nil {
		service.writeClientError(w, http.StatusBadGateway, "backend_error", err)
		return
	}
	_ = service.writeProxyResponse(w, response, "", false)
}

func (service *Service) activeImageRuntimeHoldingAConfig() (*backendRuntime, bool) {
	runtime, err := service.runtimeForBackendMode(service.currentBackendMode(), readinessImage)
	if err != nil || runtime == nil {
		return nil, false
	}
	_, filename := runtime.state.loadedModel()
	return runtime, filename != ""
}
