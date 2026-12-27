package main

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
	"tensors-router/internal/siteapi"
)

func TestTheWholeLifeOfABackendOnOneNode(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileSecure})
	goThroughTheLifeOfABackend(t, node.as(t, testAdminToken), node)
}

func TestTheWholeLifeOfABackendThroughTheMaster(t *testing.T) {
	t.Parallel()
	slave := startRuntimesSlave(t, runtimesNodeOptions{})
	master := startRuntimesMaster(t, "worker", slave.server.URL)
	throughMaster := master.as(t, testAdminToken).onNode("worker")
	goThroughTheLifeOfABackend(t, throughMaster, slave)

	if view := throughMaster.view(); view.NodeID != "worker" || view.ConnectionEncrypted {
		t.Fatalf("node = %s, encrypted = %t, want the unencrypted worker", view.NodeID, view.ConnectionEncrypted)
	}
	local := master.as(t, testAdminToken).view()
	if local.NodeID != "master" || !local.ConnectionEncrypted || local.Management.Enabled {
		t.Fatalf("the master changed as well: %+v", local)
	}
	if files := master.filesIn(t, "."); len(files) != 0 {
		t.Fatalf("the master stored %v", files)
	}
}

func goThroughTheLifeOfABackend(t *testing.T, admin caller, node *runtimesNode) {
	t.Helper()
	program := buildFakeLlamaServer(t)
	admin.enable()

	first, second := admin.install("b1", program), admin.install("b2", program)
	for _, id := range []string{first, second} {
		started := admin.call(http.MethodPost, "/llama-server/activate", `{"installation_id":"`+id+`"}`)
		decodeAnswer[siteapi.BackendOperationResponse](t, started, http.StatusAccepted)
		admin.expectOperation("activate")
	}
	llama := admin.llama()
	if llama.ActiveInstallationID != second || llama.PreviousInstallationID != first || !strings.Contains(llama.BinaryPath, second) {
		t.Fatalf("active = %s, previous = %s, binary = %s", llama.ActiveInstallationID, llama.PreviousInstallationID, llama.BinaryPath)
	}

	admin.call(http.MethodDelete, "/llama-server/installations/"+second+"/files", "").expect(t, http.StatusConflict, "backend_installation_in_use")
	admin.call(http.MethodDelete, "/sd-server/installations/"+first+"/files", "").expect(t, http.StatusNotFound, "backend_installation_not_found")
	decodeAnswer[siteapi.BackendOperationResponse](t, admin.call(http.MethodDelete, "/llama-server/installations/"+first+"/files", ""), http.StatusAccepted)
	admin.expectOperation("delete_files")
	admin.call(http.MethodPost, "/llama-server/activate", `{"installation_id":"`+first+`"}`).expect(t, http.StatusConflict, "backend_files_deleted")
	admin.call(http.MethodPost, "/llama-server/operation/cancel", "").expect(t, http.StatusConflict, "backend_operation_not_cancellable")

	changeSettingsThroughTheAPI(t, admin, node)
	readTheHistoryInPages(t, admin)
	importTheEditedConfigFile(t, admin, node)

	off := decodeAnswer[siteapi.BackendManagementResponse](t, admin.call(http.MethodPost, "/management", `{"action":"disable"}`), http.StatusOK)
	if off.Management.Enabled || off.Management.Reason != "switched_off" {
		t.Fatalf("management = %+v", off.Management)
	}
}

func changeSettingsThroughTheAPI(t *testing.T, admin caller, node *runtimesNode) {
	t.Helper()
	admin.call(http.MethodPost, "/settings", `{"values":{"llama.extra_args":"[\"--host\",\"0.0.0.0\"]"}}`).expect(t, http.StatusBadRequest, "invalid_request_error")
	admin.call(http.MethodPost, "/settings", `{"values":{"llama.extra_args":"[]"},"apply":true}`).expect(t, http.StatusBadRequest, "invalid_request_error")
	applied := admin.call(http.MethodPost, "/settings", `{"values":{"llama.extra_args":"[\"--threads\",\"4\"]"},"apply_now":true}`)
	if operations := decodeAnswer[siteapi.BackendSettingsResponse](t, applied, http.StatusAccepted).Operations; len(operations) != 1 || operations[0].BackendID != backendkind.LlamaServer {
		t.Fatalf("operations = %+v", operations)
	}
	admin.expectOperation("apply_settings")
	if arguments := node.runtime.backendSettings.Effective().Llama.ExtraArgs; !slices.Equal(arguments, []string{"--threads", "4"}) {
		t.Fatalf("extra_args = %v", arguments)
	}
	saved := admin.call(http.MethodPost, "/settings", `{"values":{"sdcpp.data_dir":"./elsewhere"}}`)
	if pending := decodeAnswer[siteapi.BackendSettingsResponse](t, saved, http.StatusOK).Management.PendingRouterRestart; !slices.Contains(pending, "sdcpp.data_dir") {
		t.Fatalf("pending = %v", pending)
	}
}

func readTheHistoryInPages(t *testing.T, admin caller) {
	t.Helper()
	first := decodeAnswer[siteapi.BackendEventsResponse](t, admin.call(http.MethodGet, "/llama-server/events?limit=2", ""), http.StatusOK)
	if len(first.Events) != 2 || first.Events[0].Action != "apply_settings" || first.NextBeforeID == 0 {
		t.Fatalf("first page = %+v", first)
	}
	rest := decodeAnswer[siteapi.BackendEventsResponse](t, admin.call(http.MethodGet, "/llama-server/events?before_id="+formatID(first.NextBeforeID), ""), http.StatusOK)
	if len(rest.Events) != 4 || rest.Events[0].ID >= first.Events[1].ID || rest.NextBeforeID != 0 {
		t.Fatalf("second page = %+v", rest)
	}
	admin.call(http.MethodGet, "/llama-server/events?limit=0", "").expect(t, http.StatusBadRequest, "invalid_request_error")
}

func importTheEditedConfigFile(t *testing.T, admin caller, node *runtimesNode) {
	t.Helper()
	node.site.rewriteConfig(t, "extra_args: []", `extra_args: ["--threads", "9"]`)
	decodeAnswer[siteapi.BackendManagementResponse](t, admin.call(http.MethodPost, "/management", `{"action":"import_again"}`), http.StatusOK)
	if arguments := node.runtime.backendSettings.Effective().Llama.ExtraArgs; !slices.Equal(arguments, []string{"--threads", "9"}) {
		t.Fatalf("extra_args = %v, want those of the edited config.yaml", arguments)
	}
	content, err := os.ReadFile(node.site.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(node.site.configPath, []byte("server: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	admin.call(http.MethodPost, "/management", `{"action":"import_again"}`).expect(t, http.StatusConflict, "config_file_invalid")
	if err := os.WriteFile(node.site.configPath, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSourcesAreCheckedAndShown(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	admin := node.as(t, testAdminToken)
	admin.enable()
	digest := strings.Repeat("ab", 32)
	admin.call(http.MethodPost, "/llama-server/source", `{"kind":"link","link_url":"https://user:password@example.com/llama.zip","link_sha256":"`+digest+`"}`).expect(t, http.StatusBadRequest, "invalid_request_error")
	stored := decodeAnswer[siteapi.BackendSourceResponse](t, admin.call(http.MethodPost, "/llama-server/source", `{"kind":"link","link_url":"https://example.com/llama.zip","link_sha256":"`+digest+`"}`), http.StatusOK)
	if shown := admin.llama(); shown.Source.LinkSHA256 != digest || shown.Source.LinkURL != stored.Source.LinkURL || shown.Update.State != "not_checked" {
		t.Fatalf("source = %+v, update = %+v", shown.Source, shown.Update)
	}
	admin.call(http.MethodPost, "/llama-server/install", `{"activate":true}`).expect(t, http.StatusConflict, "backend_source_changed")
	admin.call(http.MethodPost, "/llama-server/install", `{"release_id":"1","file_name":"llama.zip","sha256":["`+digest+`"]}`).expect(t, http.StatusConflict, "backend_source_changed")
	admin.call(http.MethodGet, "/llama-server/releases", "").expect(t, http.StatusBadRequest, "invalid_request_error")

	admin.call(http.MethodPost, "/llama-server/source", `{"kind":"link","link_url":"https://127.0.0.1/llama.zip"}`).expect(t, http.StatusOK, "")
	admin.call(http.MethodPost, "/llama-server/install", `{"link_url":"https://127.0.0.1/llama.zip"}`).expect(t, http.StatusConflict, "unchecked_file_not_confirmed")
	admin.call(http.MethodPost, "/llama-server/install", `{"link_url":"https://example.com/other.zip","accept_unchecked":true}`).expect(t, http.StatusConflict, "backend_source_changed")
	admin.call(http.MethodPost, "/llama-server/check", "").expect(t, http.StatusBadGateway, "backend_source_unavailable")
	decodeAnswer[siteapi.BackendOperationResponse](t, admin.call(http.MethodPost, "/llama-server/install", `{"link_url":"https://127.0.0.1/llama.zip","accept_unchecked":true}`), http.StatusAccepted)
	if refused := admin.finishedOperation(); refused.State != "failed" || !strings.Contains(refused.Error, "must not reach loopback") {
		t.Fatalf("a link without a SHA-256 passed the network guard: %+v", refused)
	}
}
