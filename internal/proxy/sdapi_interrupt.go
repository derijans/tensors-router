package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"tensors-router/internal/cluster"
	"tensors-router/internal/openai"
	"tensors-router/internal/proxy/clusterfan"
)

const (
	sdapiInterruptPath     = "/sdapi/v1/interrupt"
	nodeImageInterruptPath = "/router/v1/node/image/interrupt"
)

func (service *Service) handleImageInterrupt(w http.ResponseWriter, r *http.Request) {
	body, ok := readImageInterruptBody(w, r)
	if !ok {
		return
	}
	service.interruptLocalImageRuntimes(r, body)
	if service.clusterRole == cluster.RoleMaster {
		service.interruptImageNodes(r.Context(), body)
	}
	openai.WriteJSON(w, http.StatusOK, map[string]any{})
}

func (service *Service) handleNodeImageInterrupt(w http.ResponseWriter, r *http.Request) {
	body, ok := readImageInterruptBody(w, r)
	if !ok {
		return
	}
	service.interruptLocalImageRuntimes(r, body)
	openai.WriteJSON(w, http.StatusOK, map[string]any{})
}

func readImageInterruptBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if r.Body == nil {
		return nil, true
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		openai.WriteError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return nil, false
	}
	return body, true
}

func (service *Service) interruptLocalImageRuntimes(r *http.Request, body []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), clusterfan.Timeout)
	defer cancel()
	for _, runtime := range service.imageRuntimesHoldingAConfig() {
		response, err := service.forwardToPath(runtime, ctx, r, sdapiInterruptPath, body)
		if err != nil {
			service.logger.Printf("image interrupt failed runtime=%s error=%v", runtime.name, err)
			continue
		}
		_ = response.Body.Close()
		if response.StatusCode >= http.StatusBadRequest {
			service.logger.Printf("image interrupt refused runtime=%s status=%d", runtime.name, response.StatusCode)
		}
	}
}

func (service *Service) imageRuntimesHoldingAConfig() []*backendRuntime {
	seen := map[*backendRuntime]bool{}
	var holding []*backendRuntime
	for _, family := range service.backendFamilies {
		if family == nil || family.imageRuntime == nil || seen[family.imageRuntime] {
			continue
		}
		seen[family.imageRuntime] = true
		if _, filename := family.imageRuntime.state.loadedModel(); filename != "" {
			holding = append(holding, family.imageRuntime)
		}
	}
	return holding
}

func (service *Service) interruptImageNodes(ctx context.Context, body []byte) {
	results := clusterfan.Nodes(ctx, service.remoteNodeURLsHoldingAnImageModel(), func(nodeContext context.Context, nodeURL string) (struct{}, error) {
		return struct{}{}, service.clusterClient.JSON(nodeContext, http.MethodPost, nodeURL, nodeImageInterruptPath, imageInterruptNodeBody(body), nil)
	})
	for _, result := range results {
		if result.Err != nil {
			service.logger.Printf("image interrupt failed node=%s error=%v", service.nodeIDForURL(result.Target), result.Err)
		}
	}
}

func (service *Service) remoteNodeURLsHoldingAnImageModel() []string {
	if service.registry == nil {
		return nil
	}
	var nodeURLs []string
	for _, model := range service.registry.Models() {
		if model.HasImage && model.NodeID != service.nodeID {
			nodeURLs = append(nodeURLs, model.NodeURL)
		}
	}
	return nodeURLs
}

func imageInterruptNodeBody(body []byte) json.RawMessage {
	if !json.Valid(body) {
		return json.RawMessage(`{}`)
	}
	return json.RawMessage(body)
}
