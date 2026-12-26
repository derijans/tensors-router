package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tensors-router/internal/config"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/webui"
)

const (
	testWebUILogin    = "login-token-of-this-test"
	callerTokenHeader = "X-Router-Admin-Token"
)

type testWebUI struct {
	server *httptest.Server
	client *http.Client
}

func startWebUI(t *testing.T, profile string, routerURL string) testWebUI {
	t.Helper()
	routerConfig := webui.RouterConfig{URL: routerURL, Token: testAdminToken}
	process := webui.NewRouterProcess(routerConfig, t.TempDir())
	handler := webui.NewServer(webui.Config{Security: webui.SecurityConfig{Profile: profile}, Router: routerConfig}, process, webui.NewSessionManager(testWebUILogin))
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar = jar
	return testWebUI{server: server, client: client}
}

func (browser testWebUI) visitor(t *testing.T) caller {
	return caller{t: t, client: browser.client, base: browser.server.URL + "/api/backend-runtimes", headers: map[string]string{}}
}

func (browser testWebUI) loggedIn(t *testing.T) caller {
	t.Helper()
	visitor := browser.visitor(t)
	visitor.base = browser.server.URL + "/api/login"
	session := decodeAnswer[struct {
		CSRF string `json:"csrf"`
	}](t, visitor.call(http.MethodPost, "", `{"token":"`+testWebUILogin+`"}`), http.StatusOK)
	user := browser.visitor(t)
	user.headers["X-CSRF-Token"] = session.CSRF
	return user
}

func TestTheWebUILendsItsTokenOnlyToALoggedInUser(t *testing.T) {
	t.Parallel()
	const enable = `{"action":"enable"}`
	t.Run("trusted network", func(t *testing.T) {
		t.Parallel()
		for _, routerProfile := range []string{config.SecurityProfileTrustedLAN, config.SecurityProfileSecure} {
			node := startRuntimesNode(t, runtimesNodeOptions{profile: routerProfile})
			visitor := startWebUI(t, webui.SecurityProfileTrustedLAN, node.server.URL).visitor(t)
			visitor.call(http.MethodPost, "/management", enable).expect(t, http.StatusForbidden, "admin_token_required")
			visitor.upload("filename=llama-server", strings.NewReader("data"), 4).expect(t, http.StatusForbidden, "admin_token_required")
			visitor.headers[callerTokenHeader] = "wrong"
			visitor.call(http.MethodPost, "/management", enable).expect(t, http.StatusForbidden, "admin_token_required")
			visitor.headers[callerTokenHeader] = testAdminToken
			visitor.enable()
		}
	})
	t.Run("login", func(t *testing.T) {
		t.Parallel()
		node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileSecure})
		browser := startWebUI(t, webui.SecurityProfileSecure, node.server.URL)
		stranger := browser.visitor(t)
		stranger.headers[callerTokenHeader] = testAdminToken
		expectWebUIRefusal(t, stranger.call(http.MethodPost, "/management", enable), http.StatusUnauthorized)
		user := browser.loggedIn(t)
		withoutCSRF := browser.visitor(t)
		expectWebUIRefusal(t, withoutCSRF.call(http.MethodPost, "/management", enable), http.StatusForbidden)
		user.headers[callerTokenHeader] = testInferenceToken
		user.call(http.MethodPost, "/management", enable).expect(t, http.StatusForbidden, "admin_token_required")
		delete(user.headers, callerTokenHeader)
		user.enable()
	})
}

func expectWebUIRefusal(t *testing.T, refused answer, status int) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(refused.body, &body); err != nil || refused.status != status || body.Error == "" {
		t.Fatalf("status = %d, body = %s, want %d from the WebUI itself", refused.status, refused.body, status)
	}
}

func TestTheWebUIRefusesAnUploadWithoutLoginBeforeItsBodyArrives(t *testing.T) {
	t.Parallel()
	process := webui.NewRouterProcess(webui.RouterConfig{URL: "http://127.0.0.1:1"}, t.TempDir())
	server := httptest.NewServer(webui.NewServer(webui.Config{Security: webui.SecurityConfig{Profile: webui.SecurityProfileSecure}}, process, webui.NewSessionManager(testWebUILogin)))
	t.Cleanup(server.Close)
	connection := sendHead(t, server.Listener.Addr().String(), "/api/backend-runtimes/llama-server/upload?filename=a", "Content-Length: "+strconv.Itoa(announcedBytes))
	expectWebUIRefusal(t, readAnswer(t, connection), http.StatusUnauthorized)
}

func TestTheWebUIKeepsItsBodyLimitForOtherRoutes(t *testing.T) {
	t.Parallel()
	browser := startWebUI(t, webui.SecurityProfileTrustedLAN, "http://127.0.0.1:1")
	const tooLarge = 9 << 20
	for method, path := range map[string]string{http.MethodPost: "/settings", http.MethodPut: "/llama-server/activate"} {
		request := browser.visitor(t).request(method, path, io.LimitReader(endlessSpaces{}, tooLarge))
		request.ContentLength = tooLarge
		request.Header.Set("Expect", "100-continue")
		expectWebUIRefusal(t, browser.visitor(t).send(request), http.StatusRequestEntityTooLarge)
	}
}

func TestALargeUploadIsNeverHeldInMemory(t *testing.T) {
	const (
		fileSize         = 64 << 20
		allowedMegabytes = fileSize >> 21
	)
	program := buildFakeLlamaServer(t)
	slave := startRuntimesSlave(t, runtimesNodeOptions{})
	master := startRuntimesMaster(t, "worker", slave.server.URL)
	user := startWebUI(t, webui.SecurityProfileSecure, master.server.URL).loggedIn(t).onNode("worker")
	user.enable()

	content := io.MultiReader(bytes.NewReader(program), io.LimitReader(endlessSpaces{}, fileSize-int64(len(program))))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	uploaded := decodeAnswer[siteapi.BackendUploadResponse](t, user.upload("filename=llama-server&label=big", content, fileSize), http.StatusAccepted)
	runtime.ReadMemStats(&after)

	if allocated := (after.TotalAlloc - before.TotalAlloc) >> 20; allocated > allowedMegabytes {
		t.Errorf("the client, the WebUI and both routers allocated %d MiB for a file of %d MiB", allocated, fileSize>>20)
	}
	user.expectOperation("install")
	installation := user.llama().Installations[0]
	if installation.SizeBytes != fileSize || installation.Version != "big" || installation.Files[0].SHA256 != uploaded.SHA256 {
		t.Fatalf("installation = %+v, uploaded = %+v", installation, uploaded)
	}
}
