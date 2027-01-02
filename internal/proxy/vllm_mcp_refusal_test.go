package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tensors-router/internal/auth"
	"tensors-router/internal/mcp"
)

func TestMCPCallOnAVLLMModelIsRefusedBeforeAnythingIsLoaded(t *testing.T) {
	const adminKey = "admin-key-long-enough-01"
	withMCP := strings.Replace(huggingFaceVLLMConfig(t), "{", `{"mcp_enabled":true,`, 1)
	service, runtime, _ := newVLLMRefusalService(t, map[string]string{"hf": withMCP})
	service.mcpGateway = mcp.NewGateway(mcp.GatewayConfig{})
	policy, err := auth.NewPolicy(auth.PolicyConfig{AllowedCIDRs: []string{"127.0.0.0/8"}, Profile: auth.ProfileTrustedLAN, AdminKeys: []string{adminKey}})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/router/mcp?model=hf", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("Authorization", "Bearer "+adminKey)
	response := httptest.NewRecorder()

	policy.Middleware(service).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "vLLM does not support MCP") {
		t.Errorf("status = %d, body = %s", response.Code, response.Body)
	}
	if events := runtime.recorded(); len(events) != 0 {
		t.Errorf("the refused call reached the backend: %v", events)
	}
}
