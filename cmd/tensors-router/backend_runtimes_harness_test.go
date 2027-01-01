package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendkind"
	routercluster "tensors-router/internal/cluster"
	"tensors-router/internal/config"
	"tensors-router/internal/proxy/backendruntimes"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

const (
	testInferenceToken = "inference-token-of-this-test"
	testAdminToken     = "admin-token-of-this-test"
	testClusterToken   = "cluster-token-of-this-test"
	testBackendSecret  = "secret-of-a-backend-argument"

	onlyDynamicPorts = `backend:
  mode: "llama_sdcpp"
  force_disable_backend_management: %t
llama:
  backend_url: "http://127.0.0.1:0"
  extra_args: [%s]
sdcpp:
  backend_url: "http://127.0.0.1:0"
whispercpp:
  backend_url: "http://127.0.0.1:0"
auth:
  inference_keys: ["` + testInferenceToken + `"]
  admin_keys: [%s]
`
)

type runtimesNodeOptions struct {
	profile         string
	role            string
	slaveID         string
	locked          bool
	withoutAdminKey bool
	companions      []vllm.Service
	llamaArguments  []string
}

type runtimesNode struct {
	site    serveSite
	runtime *serveRuntime
	server  *httptest.Server
}

func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = fmt.Sprintf("%q", value)
	}
	return strings.Join(quoted, ", ")
}

func startRuntimesNode(t *testing.T, options runtimesNodeOptions) *runtimesNode {
	t.Helper()
	adminKeys := []string{testAdminToken}
	if options.withoutAdminKey {
		adminKeys = nil
	}
	site := newServeSite(t, fmt.Sprintf(onlyDynamicPorts, options.locked, quotedList(options.llamaArguments), quotedList(adminKeys)))
	site.rewriteConfig(t, `profile: "trusted_lan"`, fmt.Sprintf("profile: %q", options.profile))
	if options.role != "" {
		site.rewriteConfig(t, "cluster:\n", fmt.Sprintf("cluster:\n  role: %q\n  token: %q\n  node_id: %q\n  public_url: \"http://%s\"\n  master_url: \"http://127.0.0.1:1\"\n", options.role, testClusterToken, options.slaveID, site.address))
	}
	node := &runtimesNode{site: site, runtime: site.startRouter(t, options.companions...)}
	policy, err := node.runtime.newAuthPolicy()
	if err != nil {
		t.Fatal(err)
	}
	node.server = httptest.NewServer(policy.Middleware(node.runtime.router))
	t.Cleanup(node.server.Close)
	return node
}

func (site serveSite) rewriteConfig(t *testing.T, old string, replacement string) {
	t.Helper()
	content, err := os.ReadFile(site.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), old) {
		t.Fatalf("config.yaml does not contain %q", old)
	}
	if err := os.WriteFile(site.configPath, []byte(strings.Replace(string(content), old, replacement, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func startRuntimesMaster(t *testing.T, slaveID string, slaveURL string) *runtimesNode {
	t.Helper()
	master := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN, role: routercluster.RoleMaster, slaveID: "master"})
	if err := master.runtime.clusterClient.AllowBaseURLs(slaveURL); err != nil {
		t.Fatal(err)
	}
	if err := master.runtime.registry.UpdateNode(routercluster.Snapshot{ProtocolVersion: routercluster.ProtocolVersion, NodeID: slaveID, NodeURL: slaveURL}); err != nil {
		t.Fatal(err)
	}
	return master
}

func startRuntimesSlave(t *testing.T, options runtimesNodeOptions) *runtimesNode {
	t.Helper()
	options.role, options.slaveID, options.profile = routercluster.RoleSlave, "worker", config.SecurityProfileTrustedLAN
	return startRuntimesNode(t, options)
}

type caller struct {
	t       *testing.T
	client  *http.Client
	base    string
	query   string
	headers map[string]string
}

func (node *runtimesNode) as(t *testing.T, token string) caller {
	caller := caller{t: t, client: node.server.Client(), base: node.server.URL + backendruntimes.SitePath, headers: map[string]string{}}
	if token != "" {
		caller.headers["Authorization"] = "Bearer " + token
	}
	return caller
}

func (caller caller) onNode(nodeID string) caller {
	caller.query = "node_id=" + nodeID
	return caller
}

func (caller caller) request(method string, path string, body io.Reader) *http.Request {
	caller.t.Helper()
	path, query, _ := strings.Cut(path, "?")
	request, err := http.NewRequestWithContext(caller.t.Context(), method, caller.base+path+"?"+strings.Trim(caller.query+"&"+query, "&"), body)
	if err != nil {
		caller.t.Fatal(err)
	}
	for name, value := range caller.headers {
		request.Header.Set(name, value)
	}
	return request
}

type answer struct {
	status int
	body   []byte
}

func (caller caller) send(request *http.Request) answer {
	caller.t.Helper()
	response, err := caller.client.Do(request)
	if err != nil {
		caller.t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		caller.t.Fatal(err)
	}
	return answer{status: response.StatusCode, body: content}
}

func (caller caller) call(method string, path string, body string) answer {
	caller.t.Helper()
	return caller.send(caller.request(method, path, strings.NewReader(body)))
}

func (answer answer) expect(t *testing.T, status int, errorType string) {
	t.Helper()
	var refusal struct {
		Error struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	_ = json.Unmarshal(answer.body, &refusal)
	if answer.status != status || refusal.Error.Type != errorType {
		t.Fatalf("status = %d, body = %s, want %d %s", answer.status, answer.body, status, errorType)
	}
}

func decodeAnswer[T any](t *testing.T, answer answer, status int) T {
	t.Helper()
	var value T
	if answer.status != status {
		t.Fatalf("status = %d, body = %s, want %d", answer.status, answer.body, status)
	}
	if err := json.Unmarshal(answer.body, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (caller caller) enable() {
	caller.t.Helper()
	response := decodeAnswer[siteapi.BackendManagementResponse](caller.t, caller.call(http.MethodPost, "/management", `{"action":"enable"}`), http.StatusOK)
	if !response.Management.Enabled {
		caller.t.Fatalf("management = %+v", response.Management)
	}
}

func (caller caller) view() siteapi.BackendRuntimesResponse {
	caller.t.Helper()
	return decodeAnswer[siteapi.BackendRuntimesResponse](caller.t, caller.call(http.MethodGet, "", ""), http.StatusOK)
}

func (caller caller) llama() siteapi.BackendRuntimeOverview {
	caller.t.Helper()
	for _, backend := range caller.view().Backends {
		if backend.ID == backendkind.LlamaServer {
			return backend
		}
	}
	caller.t.Fatal("llama-server is not shown")
	return siteapi.BackendRuntimeOverview{}
}

func (caller caller) finishedOperation() siteapi.BackendOperation {
	caller.t.Helper()
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		if operation := caller.llama().Operation; operation != nil && operation.State != "running" {
			return *operation
		}
		time.Sleep(20 * time.Millisecond)
	}
	caller.t.Fatal("the operation did not finish")
	return siteapi.BackendOperation{}
}

func (caller caller) expectOperation(action string) siteapi.BackendOperation {
	caller.t.Helper()
	operation := caller.finishedOperation()
	if operation.Action != action || operation.State != "succeeded" {
		caller.t.Fatalf("operation = %+v, want a finished %s", operation, action)
	}
	return operation
}

func (caller caller) upload(query string, content io.Reader, size int64) answer {
	caller.t.Helper()
	request := caller.request(http.MethodPut, "/llama-server/upload?"+query, content)
	request.ContentLength = size
	return caller.send(request)
}

func (caller caller) install(label string, program []byte) string {
	caller.t.Helper()
	uploaded := decodeAnswer[siteapi.BackendUploadResponse](caller.t, caller.upload("filename=llama-server&label="+label, bytes.NewReader(program), int64(len(program))), http.StatusAccepted)
	caller.expectOperation("install")
	return uploaded.Operation.InstallationID
}

func (node *runtimesNode) filesIn(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(node.runtime.cfg.Backend.ManagementDir, folder))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (node *runtimesNode) expectNoUploadLeftBehind(t *testing.T) {
	t.Helper()
	if staged, installed := node.filesIn(t, ".staging"), node.filesIn(t, backendkind.LlamaServer); len(staged)+len(installed) > 0 {
		t.Fatalf("files left behind: staged %v, installed %v", staged, installed)
	}
}
