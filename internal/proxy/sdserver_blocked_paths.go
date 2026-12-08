package proxy

import (
	"net/http"
	"path"
	"strings"

	"tensors-router/internal/openai"
)

const sdServerRemovedUpscalePath = "/sdcpp/v1/upscale"

func rejectBlockedSDServerPath(w http.ResponseWriter, requestPath string) bool {
	message, blocked := sdServerBlockedPath(requestPath)
	if blocked {
		openai.WriteError(w, http.StatusNotFound, "not_found", message)
	}
	return blocked
}

func sdServerBlockedPath(requestPath string) (string, bool) {
	normalized := normalizedSDServerPath(requestPath)
	switch {
	case isSDServerModelManagementPath(normalized):
		return "direct sd-server model management is disabled", true
	case isSDServerDGLPath(normalized):
		return "sd-server DGL scripts and jobs are disabled behind the router", true
	case isSDServerMediaViewPath(normalized):
		return "sd-server media view is disabled behind the router", true
	case normalized == sdServerRemovedUpscalePath:
		return "/sdcpp/v1/upscale was removed in stable-diffusion.cpp master-1121", true
	default:
		return "", false
	}
}

func normalizedSDServerPath(requestPath string) string {
	return strings.ToLower(path.Clean("/" + requestPath))
}

func isSDServerModelManagementPath(normalized string) bool {
	return normalized == "/sdcpp/v1/models" || strings.HasPrefix(normalized, "/sdcpp/v1/models/") || normalized == "/sdcpp/v1/model-files" || normalized == "/sdcpp/v1/recipes"
}

func isSDServerDGLPath(normalized string) bool {
	return normalized == "/sdcpp/v1/dgl" || strings.HasPrefix(normalized, "/sdcpp/v1/dgl/")
}

func isSDServerMediaViewPath(normalized string) bool {
	return normalized == "/sdcpp/v1/view" || strings.HasPrefix(normalized, "/sdcpp/v1/view/")
}
