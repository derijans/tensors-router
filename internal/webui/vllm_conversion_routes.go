package webui

import (
	"errors"
	"net/http"

	"tensors-router/internal/transportbody"
)

const (
	vllmConversionsPath       = "/api/vllm-conversions"
	routerVLLMConversionsPath = "/router/v1/site/vllm-conversions"
	conversionUploadPath      = "/drafts/file"
)

var vllmConversionRoutes = []apiRoute{
	proxied(vllmConversionsPath+"/preview", routerVLLMConversionsPath+"/preview", http.MethodPost),
	proxied(vllmConversionsPath+"/drafts", routerVLLMConversionsPath+"/drafts", http.MethodPost),
	proxied(vllmConversionsPath+"/apply", routerVLLMConversionsPath+"/apply", http.MethodPost),
	proxied(vllmConversionsPath+"/waiting", routerVLLMConversionsPath+"/waiting", http.MethodGet),
	proxied(vllmConversionsPath+"/waiting/cancel", routerVLLMConversionsPath+"/waiting/cancel", http.MethodPost),
	{path: vllmConversionsPath + conversionUploadPath, methods: []string{http.MethodPut}, handle: (*Server).proxyConversionUpload, streamsBody: true},
}

func (server *Server) proxyConversionUpload(w http.ResponseWriter, r *http.Request) {
	content := transportbody.NewArrivingBody(w, r.Body, transportbody.LongestUploadPause)
	defer content.Close()
	forwarding, cancel := content.ForwardingContext(r.Context())
	defer cancel(nil)
	r = r.WithContext(forwarding)
	r.Body = content
	request, _, ok := server.newRouterProxyRequest(w, r, routerRequest{method: r.Method, path: routerVLLMConversionsPath + conversionUploadPath, token: server.routerToken(), streamBody: true})
	if !ok {
		return
	}
	request.Header.Set(headerContentType, "application/octet-stream")
	request.Header.Set("Accept", mediaTypeJSON)
	request.Header.Set("Expect", "100-continue")
	response, err := server.withoutRedirects().Do(request)
	switch {
	case errors.Is(err, transportbody.ErrBodyStalled):
		writeTypedWebError(w, http.StatusRequestTimeout, "upload_stalled", transportbody.ErrBodyStalled.Error())
	case err != nil:
		writeWebError(w, http.StatusBadGateway, err.Error())
	default:
		writeRouterResponse(w, response)
	}
}
