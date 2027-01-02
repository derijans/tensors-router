package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/openai"
	"tensors-router/internal/proxy/vllminstall"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
	"tensors-router/internal/webui"
)

const (
	allowUnverified  = `{"values":{"vllm.allow_unverified_install":"true"}}`
	refuseUnverified = `{"values":{"vllm.allow_unverified_install":"false"}}`
)

type hostWithoutGPU struct{ gpuAdded *atomic.Bool }

func (hostWithoutGPU) Detect(context.Context) (vllm.Detection, error) {
	return vllm.Detection{OS: "linux", Architecture: "amd64", Devices: []string{"cpu"}}, nil
}

func (host hostWithoutGPU) DevicePresent(device string) bool {
	return device == "cpu" || host.gpuAdded != nil && host.gpuAdded.Load()
}

type instantInstaller struct{}

func (instantInstaller) Download(context.Context, vllm.Artifact, string, func(int64)) error {
	return nil
}

func (instantInstaller) InstallGGUFPlugin(context.Context, vllm.Profile, string) error { return nil }

func (instantInstaller) Install(_ context.Context, _ vllm.Profile, _ map[string]string, environment string, _ func(string) error) error {
	for _, interpreter := range []string{"bin/python", "Scripts/python.exe"} {
		path := filepath.Join(environment, filepath.FromSlash(interpreter))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte("python"), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (instantInstaller) Test(context.Context, vllm.Profile, string) error { return nil }

func (instantInstaller) DeviceUsable(context.Context, string, string) bool { return false }

func companionWithoutSignedPackages(t *testing.T) vllm.Service {
	t.Helper()
	return companionOn(t, hostWithoutGPU{})
}

func companionOn(t *testing.T, host hostWithoutGPU) vllm.Service {
	t.Helper()
	manager, err := vllm.NewManager(vllm.ManagerOptions{
		DataDir:        filepath.Join(t.TempDir(), "vllm"),
		ManifestSource: vllm.NoAuthorizedManifestSource{},
		Detector:       host,
		Downloader:     instantInstaller{},
		Installer:      instantInstaller{},
		SmokeTester:    instantInstaller{},
		UnverifiedPackages: func(settings vllm.InstallSettings) vllm.ManifestSource {
			return vllm.UnverifiedManifestSource{Settings: settings, OperatingSystem: "linux", Architecture: "amd64"}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func (caller caller) ofInstalls() caller {
	caller.base = strings.Replace(caller.base, "/backend-runtimes", "/nodes/backends", 1)
	return caller
}

func installOn(nodeID string, profile string) string {
	return fmt.Sprintf(`{"node_id":%q,"backend_id":"vllm","profile":%q}`, nodeID, profile)
}

func (caller caller) vllmState(nodeID string) siteapi.NodeStateBackend {
	caller.t.Helper()
	caller.base = strings.Replace(caller.base, "/backend-runtimes", "/nodes/state", 1)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		state := decodeAnswer[siteapi.NodeState](caller.t, caller.call(http.MethodGet, "?node_id="+nodeID, ""), http.StatusOK)
		for _, backend := range state.Backends {
			if backend.ID == vllm.BackendID && backend.LifecycleState != vllm.LifecycleInitializing {
				return backend
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	caller.t.Fatal("the install did not finish")
	return siteapi.NodeStateBackend{}
}

func (caller caller) installVLLM(nodeID string, profile string) siteapi.NodeStateBackend {
	caller.t.Helper()
	decodeAnswer[siteapi.BackendInitializationJob](caller.t, caller.ofInstalls().call(http.MethodPost, "/init", installOn(nodeID, profile)), http.StatusAccepted)
	return caller.vllmState(nodeID)
}

func TestVLLMInstallsNeedAnAdminTokenInEveryProfile(t *testing.T) {
	for profile, refusal := range map[string]struct {
		status    int
		errorType string
	}{
		config.SecurityProfileSecure:     {http.StatusUnauthorized, ""},
		config.SecurityProfileTrustedLAN: {http.StatusForbidden, "admin_token_required"},
	} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			node := startRuntimesNode(t, runtimesNodeOptions{profile: profile, role: "master", slaveID: "master", companions: []vllm.Service{companionWithoutSignedPackages(t)}})
			for _, token := range []string{"", testInferenceToken, testClusterToken, "unknown"} {
				for _, nodeID := range []string{"master", "worker"} {
					node.as(t, token).ofInstalls().call(http.MethodPost, "/init", installOn(nodeID, "cpu")).expect(t, refusal.status, refusal.errorType)
					node.as(t, token).ofInstalls().call(http.MethodPost, "/init/cancel", installOn(nodeID, "")).expect(t, refusal.status, refusal.errorType)
				}
				node.as(t, token).call(http.MethodPost, "/settings", allowUnverified).expect(t, refusal.status, refusal.errorType)
			}
			admin := node.as(t, testAdminToken)
			if state := admin.vllmState("master"); state.InitializationJobID != "" {
				t.Fatalf("a refused request started an install: %+v", state)
			}
			if state := admin.installVLLM("master", "cpu"); state.InitializationJobID == "" {
				t.Fatalf("the admin token did not start an install: %+v", state)
			}
		})
	}
}

func TestTheStoredOptInDecidesTheNextInstallWithoutARestart(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN, role: "master", slaveID: "master", companions: []vllm.Service{companionWithoutSignedPackages(t)}})
	admin := node.as(t, testAdminToken)
	admin.enable()

	if refused := admin.installVLLM("master", "cuda"); refused.LifecycleState != vllm.LifecycleFailed || !strings.Contains(refused.Error, "allow_unverified_install") {
		t.Fatalf("installed without the opt-in: %+v", refused)
	}
	admin.ofInstalls().call(http.MethodPost, "/init", `{"node_id":"master","backend_id":"vllm","settings":{"allow_unverified":true}}`).expect(t, http.StatusBadRequest, "invalid_request_error")
	if answer := admin.call(http.MethodPost, "/settings", allowUnverified); answer.status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", answer.status, answer.body)
	}
	installed := admin.installVLLM("master", "cuda")
	if installed.LifecycleState != vllm.LifecycleReady || installed.InstallDevice != "cuda" || !installed.InstallDeviceMissing || installed.InstallProof != vllm.InstallProofImport {
		t.Fatalf("the node state hides what was installed: %+v", installed)
	}
	if answer := admin.call(http.MethodPost, "/settings", refuseUnverified); answer.status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", answer.status, answer.body)
	}
	kept := admin.installVLLM("master", "cpu")
	if kept.LifecycleState != vllm.LifecycleReady || kept.InstallDevice != "cuda" || !strings.Contains(kept.LastInstallError, "allow_unverified_install") {
		t.Fatalf("a withdrawn opt-in did not stop the next install: %+v", kept)
	}
}

func TestTheNodeStateFollowsAGPUAddedAfterTheInstall(t *testing.T) {
	t.Parallel()
	gpuAdded := &atomic.Bool{}
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN, role: "master", slaveID: "master", companions: []vllm.Service{companionOn(t, hostWithoutGPU{gpuAdded: gpuAdded})}})
	admin := node.as(t, testAdminToken)
	admin.enable()
	admin.call(http.MethodPost, "/settings", allowUnverified)
	if installed := admin.installVLLM("master", "cuda"); !installed.InstallDeviceMissing || installed.InstallDeviceUnusable {
		t.Fatalf("state = %+v", installed)
	}
	gpuAdded.Store(true)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		state := admin.vllmState("master")
		if state.InstallDeviceMissing {
			t.Fatalf("an added GPU is still reported as missing: %+v", state)
		}
		if state.InstallDeviceUnusable {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the node state never said that the GPU cannot be used")
}

func TestEachNodeInstallsWithItsOwnSettings(t *testing.T) {
	t.Parallel()
	slave := startRuntimesSlave(t, runtimesNodeOptions{companions: []vllm.Service{companionWithoutSignedPackages(t)}})
	master := startRuntimesMaster(t, "worker", slave.server.URL)
	admin := master.as(t, testAdminToken)
	admin.enable()
	admin.call(http.MethodPost, "/settings", allowUnverified)

	offered := decodeAnswer[siteapi.BackendInstallProfiles](t, admin.ofInstalls().call(http.MethodGet, "/profiles?node_id=worker&backend_id=vllm", ""), http.StatusOK)
	if offered.NodeID != "worker" || offered.UnverifiedInstallAllowed || len(offered.Profiles) != 3 || offered.Profiles[0].BlockedReason == "" {
		t.Fatalf("offered = %+v", offered)
	}
	if refused := admin.installVLLM("worker", "cpu"); refused.LifecycleState != vllm.LifecycleFailed {
		t.Fatalf("the opt-in of the master was used on another node: %+v", refused)
	}
	admin.onNode("worker").enable()
	admin.onNode("worker").call(http.MethodPost, "/settings", allowUnverified)
	if installed := admin.installVLLM("worker", "cpu"); installed.LifecycleState != vllm.LifecycleReady || installed.InstallDevice != "cpu" {
		t.Fatalf("state = %+v", installed)
	}
	cancelled := decodeAnswer[siteapi.BackendInitializationJob](t, admin.ofInstalls().call(http.MethodPost, "/init/cancel", installOn("worker", "")), http.StatusOK)
	if cancelled.State != vllm.JobCompleted || cancelled.SelectedProfile != "cpu" {
		t.Fatalf("cancelling answered with another job: %+v", cancelled)
	}
}

func TestOnlyASlaveIsInstalledWithTheClusterToken(t *testing.T) {
	t.Parallel()
	master := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN, role: "master", slaveID: "master"})
	slave := startRuntimesSlave(t, runtimesNodeOptions{})
	for _, attempt := range []struct{ method, path string }{{http.MethodPost, "/init"}, {http.MethodPost, "/init/cancel"}, {http.MethodGet, "/profiles"}} {
		for token, want := range map[string]int{testClusterToken: http.StatusNotFound, testAdminToken: http.StatusUnauthorized, "": http.StatusUnauthorized} {
			direct := master.as(t, token)
			direct.base = master.server.URL + vllminstall.NodePath
			if got := direct.call(attempt.method, attempt.path, installOn("master", "")); got.status != want {
				t.Errorf("%s with token %q: status = %d, want %d", attempt.path, token, got.status, want)
			}
		}
		slave.as(t, testAdminToken).ofInstalls().call(attempt.method, attempt.path, installOn("worker", "")).expect(t, http.StatusNotFound, "not_found")
	}
}

func TestOlderNodesAreNamedAndStillAcceptAnInstall(t *testing.T) {
	t.Parallel()
	received := make(chan string, 1)
	slave := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != vllminstall.NodePath+"/init" {
			openai.WriteEndpointNotFound(w)
			return
		}
		content := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(content)
		received <- string(content)
		openai.WriteJSON(w, http.StatusAccepted, map[string]any{"job_id": "job", "backend_id": "vllm", "state": "running"})
	}))
	t.Cleanup(slave.Close)
	admin := startRuntimesMaster(t, "worker", slave.URL).as(t, testAdminToken).ofInstalls()
	admin.call(http.MethodGet, "/profiles?node_id=worker&backend_id=vllm", "").expect(t, http.StatusNotImplemented, "node_update_required")
	admin.call(http.MethodGet, "/profiles?node_id=unknown&backend_id=vllm", "").expect(t, http.StatusNotFound, "node_not_found")
	if answer := admin.call(http.MethodPost, "/init", `{"node_id":"worker","backend_id":"vllm"}`); answer.status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", answer.status, answer.body)
	}
	if body := <-received; body != `{"node_id":"worker","backend_id":"vllm"}` {
		t.Fatalf("an older node got %s", body)
	}
}

func TestTheWebUIDoesNotLendItsTokenForInstalls(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN, role: "master", slaveID: "master", companions: []vllm.Service{companionWithoutSignedPackages(t)}})
	visitor := startWebUI(t, webui.SecurityProfileTrustedLAN, node.server.URL).visitor(t).ofInstalls()
	for _, path := range []string{"/init", "/init/cancel"} {
		visitor.call(http.MethodPost, path, installOn("master", "cpu")).expect(t, http.StatusForbidden, "admin_token_required")
	}
	visitor.headers[callerTokenHeader] = testAdminToken
	if started := visitor.call(http.MethodPost, "/init", installOn("master", "cpu")); started.status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", started.status, started.body)
	}
	node.as(t, testAdminToken).vllmState("master")
}

func TestTheCompanionStartsWithTheStoredOptIn(t *testing.T) {
	site := newServeSite(t, "")
	for _, allowed := range []string{"true", "false"} {
		site.enableManagement(t, site.portableDefaults(), backendsettings.Values{"vllm.allow_unverified_install": allowed})
		runtime := site.openRuntime(t)
		if started := vllmClientConfig(site.configPath, runtime.cfg.VLLM).InstallSettings(); fmt.Sprint(started.AllowUnverified) != allowed {
			t.Errorf("stored %s, but the companion resumes an install with %+v", allowed, started)
		}
		if err := runtime.close(); err != nil {
			t.Fatal(err)
		}
	}
}
