package main

import (
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/config"
	"tensors-router/internal/proxy/backendruntimes"
	"tensors-router/internal/proxy/routing"
	"tensors-router/internal/webui"
)

const sampleInstallation = "0123abcd"

func backendRuntimeRoutes(clusterOnly bool) []routing.Route {
	component := backendruntimes.New(nil, backendruntimes.Config{}, 1, log.New(io.Discard, "", 0))
	return slices.DeleteFunc(component.Routes(), func(route routing.Route) bool { return route.ClusterOnly != clusterOnly })
}

func requestedPath(route routing.Route, root string) string {
	path := route.Path
	if route.Prefix {
		path += sampleInstallation + route.Suffix
	}
	return strings.TrimPrefix(path, root)
}

func isOpenToEveryReader(route routing.Route) bool {
	return route.Method == http.MethodGet && (route.Path == backendruntimes.SitePath || strings.HasSuffix(route.Path, "/events"))
}

func protectedSitePaths() []routing.Route {
	return slices.DeleteFunc(backendRuntimeRoutes(false), isOpenToEveryReader)
}

func TestEveryBackendRuntimeRouteIsKnown(t *testing.T) {
	const backends, perBackend, general = 4, 9, 3
	want := backends*perBackend + general
	if site, node := len(backendRuntimeRoutes(false)), len(backendRuntimeRoutes(true)); site != want || node != want {
		t.Fatalf("%d site routes and %d node routes, want %d each", site, node, want)
	}
	if open := want - len(protectedSitePaths()); open != backends+1 {
		t.Fatalf("%d site routes are open to every reader, want %d", open, backends+1)
	}
}

func TestBackendRuntimeChangesNeedAnAdminTokenInEveryProfile(t *testing.T) {
	refusals := map[string]struct {
		status    int
		errorType string
	}{
		config.SecurityProfileSecure:     {http.StatusUnauthorized, ""},
		config.SecurityProfileTrustedLAN: {http.StatusForbidden, "admin_token_required"},
	}
	for profile, refusal := range refusals {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			node := startRuntimesNode(t, runtimesNodeOptions{profile: profile, role: "master", slaveID: "master"})
			for _, route := range protectedSitePaths() {
				path := requestedPath(route, backendruntimes.SitePath)
				for _, token := range []string{"", testInferenceToken, testClusterToken, "unknown"} {
					node.as(t, token).call(route.Method, path, "{}").expect(t, refusal.status, refusal.errorType)
					node.as(t, token).onNode("worker").call(route.Method, path, "{}").expect(t, refusal.status, refusal.errorType)
				}
				if admitted := node.as(t, testAdminToken).call(route.Method, path, "{}"); admitted.status == http.StatusForbidden || admitted.status == http.StatusUnauthorized {
					t.Errorf("%s %s refused the admin token: %d %s", route.Method, path, admitted.status, admitted.body)
				}
			}
			if node.as(t, testAdminToken).view().Management.Enabled {
				t.Fatal("a refused request switched backend management on")
			}
		})
	}
}

func TestReadingIsOpenInATrustedNetworkOnly(t *testing.T) {
	t.Parallel()
	trusted := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	secure := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileSecure})
	for _, path := range []string{"", "/llama-server/events"} {
		if open := trusted.as(t, "").call(http.MethodGet, path, ""); open.status != http.StatusOK {
			t.Errorf("trusted_lan answered %q with %d", path, open.status)
		}
		secure.as(t, "").call(http.MethodGet, path, "").expect(t, http.StatusUnauthorized, "")
	}
}

func TestARouterWithoutAnAdminTokenSaysHowToGetOne(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileSecure, withoutAdminKey: true})
	refused := node.as(t, "").call(http.MethodPost, "/management", `{"action":"enable"}`)
	refused.expect(t, http.StatusForbidden, "admin_token_required")
	if !strings.Contains(string(refused.body), "Security tab") {
		t.Fatalf("body = %s", refused.body)
	}
}

func TestTheOverviewShowsNoSecrets(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{
		profile: config.SecurityProfileTrustedLAN, role: "slave", slaveID: "worker", llamaArguments: []string{"--hf-token", testBackendSecret},
	})
	caller := node.as(t, testClusterToken)
	caller.base = node.server.URL + backendruntimes.NodePath
	shown := caller.call(http.MethodGet, "", "")
	if shown.status != http.StatusOK || !strings.Contains(string(shown.body), "--hf-token") {
		t.Fatalf("status = %d, body = %s", shown.status, shown.body)
	}
	for _, secret := range []string{testInferenceToken, testAdminToken, testClusterToken, testBackendSecret} {
		if strings.Contains(string(shown.body), secret) {
			t.Errorf("the overview shows %s", secret)
		}
	}
}

func TestOnlyASlaveIsManagedWithTheClusterToken(t *testing.T) {
	t.Parallel()
	master := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN, role: "master", slaveID: "master"})
	slave := startRuntimesSlave(t, runtimesNodeOptions{})
	for _, route := range backendRuntimeRoutes(true) {
		path := requestedPath(route, backendruntimes.NodePath)
		toMaster := master.as(t, testClusterToken)
		toMaster.base = master.server.URL + backendruntimes.NodePath
		toMaster.call(route.Method, path, "{}").expect(t, http.StatusNotFound, "not_found")
		slave.as(t, testAdminToken).call(route.Method, path, "{}").expect(t, http.StatusNotFound, "not_found")
		for _, token := range []string{"", testAdminToken, testInferenceToken} {
			toSlave := slave.as(t, token)
			toSlave.base = slave.server.URL + backendruntimes.NodePath
			toSlave.call(route.Method, path, "{}").expect(t, http.StatusUnauthorized, "")
		}
	}
}

func TestTheForceSwitchRefusesEveryChange(t *testing.T) {
	t.Parallel()
	slave := startRuntimesSlave(t, runtimesNodeOptions{locked: true})
	master := startRuntimesMaster(t, "worker", slave.server.URL)
	fromMaster := master.as(t, testAdminToken).onNode("worker")
	direct := slave.as(t, testClusterToken)
	direct.base = slave.server.URL + backendruntimes.NodePath
	for _, route := range protectedSitePaths() {
		path := requestedPath(route, backendruntimes.SitePath)
		fromMaster.call(route.Method, path, "{}").expect(t, http.StatusConflict, "backend_management_locked")
		direct.call(route.Method, path, "{}").expect(t, http.StatusConflict, "backend_management_locked")
	}
	if management := fromMaster.view().Management; !management.Locked || management.Enabled {
		t.Fatalf("management = %+v", management)
	}
}

func TestChangesNeedManagementToBeOnAndTheRouterToStay(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	admin := node.as(t, testAdminToken)
	for _, route := range protectedSitePaths() {
		if path := requestedPath(route, backendruntimes.SitePath); path != "/management" {
			admin.call(route.Method, path, "{}").expect(t, http.StatusConflict, "backend_management_disabled")
		}
	}
	node.runtime.router.BeginDrain()
	for _, route := range protectedSitePaths() {
		admin.call(route.Method, requestedPath(route, backendruntimes.SitePath), "{}").expect(t, http.StatusServiceUnavailable, "router_draining")
	}
}

func TestAnAnonymousVisitorCannotMakeAnAdminTokenForBackendRuntimes(t *testing.T) {
	t.Parallel()
	const ownToken, enable = "token-that-a-visitor-chose-0123456789", `{"action":"enable"}`
	const createToken = `{"name":"mine","role":"admin","value":"` + ownToken + `"}`
	for _, routerProfile := range []string{config.SecurityProfileTrustedLAN, config.SecurityProfileSecure} {
		node := startRuntimesNode(t, runtimesNodeOptions{profile: routerProfile})
		direct, throughWebUI := node.as(t, ""), startWebUI(t, webui.SecurityProfileTrustedLAN, node.server.URL).visitor(t)
		direct.base = node.server.URL + "/router/v1/site/security"
		throughWebUI.base = strings.Replace(throughWebUI.base, "/api/backend-runtimes", "/api/security", 1)
		if status := direct.call(http.MethodPost, "/tokens", createToken).status; status != http.StatusForbidden && status != http.StatusUnauthorized {
			t.Errorf("a %s router answered a token request without a token with %d", routerProfile, status)
		}
		throughWebUI.call(http.MethodPost, "/tokens", createToken).expect(t, http.StatusForbidden, "admin_token_required")
		if status := node.as(t, ownToken).call(http.MethodPost, "/management", enable).status; status == http.StatusOK {
			t.Errorf("a visitor of a %s router switched backend management on", routerProfile)
		}
	}
}
