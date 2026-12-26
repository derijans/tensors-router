package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tensors-router/internal/cluster"
	"tensors-router/internal/credentialstore"
)

func storeToken(t *testing.T, live *credentialstore.Live, name string, role credentialstore.Role) (string, string) {
	t.Helper()
	token, secret, err := live.Store().CreateToken(t.Context(), credentialstore.NewToken{Name: name, Role: role})
	if err != nil {
		t.Fatal(err)
	}
	if err := live.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	return token.ID, secret
}

func expectAdminTokenRequired(t *testing.T, answered *httptest.ResponseRecorder, attempt string) {
	t.Helper()
	if answered.Code != http.StatusForbidden || !strings.Contains(answered.Body.String(), `"admin_token_required"`) {
		t.Errorf("%s was answered with %d: %s", attempt, answered.Code, answered.Body)
	}
}

func TestAnExistingAdminTokenProtectsTheTokensOfTheRouter(t *testing.T) {
	routes, live := newSecurityTestRoutes(t)
	router := http.HandlerFunc(routes.serve)
	adminID, admin := storeToken(t, live, "admin", credentialstore.RoleAdmin)
	clusterID, cluster := storeToken(t, live, "cluster", credentialstore.RoleCluster)
	_, inference := storeToken(t, live, "inference", credentialstore.RoleInference)

	attempts := []struct{ method, path, body string }{
		{http.MethodPost, securityTokensPath, `{"name":"mine","role":"admin"}`},
		{http.MethodDelete, securityTokensPath + "/" + adminID, ""},
		{http.MethodDelete, securityTokensPath + "//" + adminID, ""},
		{http.MethodGet, securityTokensPath + "/" + clusterID + "/secret", ""},
	}
	for _, attempt := range attempts {
		for _, token := range []string{"", inference, cluster, "unknown"} {
			expectAdminTokenRequired(t, serveSecurityRequest(router, attempt.method, attempt.path, attempt.body, token), attempt.method+" "+attempt.path)
		}
	}
	if keys := live.KeyHashes(); len(keys.Admin) != 1 || len(keys.Cluster) != 1 {
		t.Fatalf("a refused request changed the tokens: %d admin, %d cluster", len(keys.Admin), len(keys.Cluster))
	}
	revealed := serveSecurityRequest(router, http.MethodGet, securityTokensPath+"/"+clusterID+"/secret", "", admin)
	if revealed.Code != http.StatusOK || !strings.Contains(revealed.Body.String(), cluster) {
		t.Fatalf("the admin token cannot reveal the cluster token: %d %s", revealed.Code, revealed.Body)
	}
	if deleted := serveSecurityRequest(router, http.MethodDelete, securityTokensPath+"/"+clusterID, "", admin); deleted.Code != http.StatusNoContent {
		t.Fatalf("the admin token cannot delete a token: %d %s", deleted.Code, deleted.Body)
	}
}

func TestAnExistingAdminTokenProtectsTheTokensOfTheNodes(t *testing.T) {
	testCluster := newSecurityTestCluster(t)
	_, admin := storeToken(t, testCluster.masterLive, "admin", credentialstore.RoleAdmin)
	slaveTokenID, _ := storeToken(t, testCluster.slaveLive, "slave-admin", credentialstore.RoleAdmin)
	const newToken = `{"name":"mine","role":"admin"}`

	expectAdminTokenRequired(t, serveSecurityRequest(testCluster.master, http.MethodPost, masterRelayPath("tokens"), newToken, ""), "creating a token on a node")
	expectAdminTokenRequired(t, serveSecurityRequest(testCluster.master, http.MethodDelete, masterRelayPath("tokens/"+slaveTokenID), "", ""), "deleting a token of a node")
	if keys := testCluster.slaveLive.KeyHashes(); len(keys.Admin) != 1 {
		t.Fatalf("a refused request changed the tokens of the node: %d admin", len(keys.Admin))
	}
	if created := serveSecurityRequest(testCluster.master, http.MethodPost, masterRelayPath("tokens"), newToken, admin); created.Code != http.StatusCreated {
		t.Fatalf("the admin token cannot create a token on a node: %d %s", created.Code, created.Body)
	}
}

func TestASlaveKeepsItsTokensEvenWithoutAnAdminToken(t *testing.T) {
	live := openTestCredentials(t)
	slave := newSecurityClusterService(t, cluster.RoleSlave, "worker", live, nil)
	clusterID, secret := storeToken(t, live, "cluster", credentialstore.RoleCluster)
	for _, token := range []string{"", secret} {
		revealed := serveSecurityRequest(slave, http.MethodGet, securityTokensPath+"/"+clusterID+"/secret", "", token)
		expectAdminTokenRequired(t, revealed, "revealing the cluster token")
		if strings.Contains(revealed.Body.String(), secret) {
			t.Error("the refusal contains the cluster token")
		}
		expectAdminTokenRequired(t, serveSecurityRequest(slave, http.MethodPost, securityTokensPath, `{"name":"mine","role":"admin"}`, token), "creating the first admin token")
		expectAdminTokenRequired(t, serveSecurityRequest(slave, http.MethodDelete, securityTokensPath+"/"+clusterID, "", token), "deleting the cluster token")
	}
}

func TestTheMasterCreatesTheFirstAdminTokenOfASlave(t *testing.T) {
	testCluster := newSecurityTestCluster(t)
	_, admin := storeToken(t, testCluster.masterLive, "admin", credentialstore.RoleAdmin)
	created := serveSecurityRequest(testCluster.master, http.MethodPost, masterRelayPath("tokens"), `{"name":"first","role":"admin"}`, admin)
	if created.Code != http.StatusCreated || len(testCluster.slaveLive.KeyHashes().Admin) != 1 {
		t.Fatalf("status = %d, body = %s", created.Code, created.Body)
	}
}

func TestTheClusterTokenOpensNoSecurityRouteOfAMaster(t *testing.T) {
	for _, role := range []string{cluster.RoleMaster, cluster.RoleStandalone} {
		live := openTestCredentials(t)
		router := newSecurityClusterService(t, role, "main", live, nil)
		for _, call := range []struct{ method, suffix string }{
			{http.MethodPost, "tokens"}, {http.MethodPost, "cluster-token"}, {http.MethodPost, "trust"}, {http.MethodPost, "profile"},
			{http.MethodPost, "certificates/generate"}, {http.MethodPost, "install"}, {http.MethodPost, "csr"}, {http.MethodGet, "summary"},
		} {
			answered := serveSecurityRequest(router, call.method, securityNodePath+"/"+call.suffix, `{"name":"mine","role":"admin","value":"0123456789abcdef0123456789abcdef"}`, securityTestClusterToken)
			if answered.Code != http.StatusNotFound {
				t.Errorf("a %s answered %s %s with %d: %s", role, call.method, call.suffix, answered.Code, answered.Body)
			}
		}
		if keys := live.KeyHashes(); len(keys.Admin)+len(keys.Cluster) != 0 {
			t.Errorf("the cluster token created tokens on a %s", role)
		}
	}
}
