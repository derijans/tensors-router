package backendruntimes

import (
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/cluster"
)

func TestARelayedUploadThatStallsIsNotBlamedOnTheNode(t *testing.T) {
	node := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }))
	t.Cleanup(node.Close)
	component := New(relayDeps{client: cluster.NewClient("cluster-token", node.URL)}, Config{}, 1<<30, log.New(io.Discard, "", 0))
	component.uploads.longestPause = 100 * time.Millisecond
	master := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		component.relayUpload(w, r, node.URL, NodePath+"/llama-server/upload")
	}))
	t.Cleanup(master.Close)
	connection, err := net.Dial("tcp", master.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if _, err := io.WriteString(connection, "PUT / HTTP/1.1\r\nHost: master\r\nContent-Length: 1000\r\n\r\nonly this"); err != nil {
		t.Fatal(err)
	}
	if err := connection.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	answered, _ := io.ReadAll(connection)
	if !strings.HasPrefix(string(answered), "HTTP/1.1 408 ") || !strings.Contains(string(answered), `"upload_stalled"`) || strings.Contains(string(answered), node.URL) {
		t.Fatalf("answer = %s", answered)
	}
}

type relayDeps struct {
	Deps
	client *cluster.Client
}

func (deps relayDeps) ClusterClient() *cluster.Client { return deps.client }
