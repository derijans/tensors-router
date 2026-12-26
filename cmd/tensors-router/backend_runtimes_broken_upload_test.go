package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"tensors-router/internal/config"
	"tensors-router/internal/proxy/backendruntimes"
)

type breakableClient struct {
	*http.Client
	mu          sync.Mutex
	connections []net.Conn
}

func newBreakableClient(server *httptest.Server) *breakableClient {
	client := &breakableClient{}
	trusting := server.Client().Transport.(*http.Transport).Clone()
	trusting.DialContext = func(ctx context.Context, network string, address string) (net.Conn, error) {
		connection, err := (&net.Dialer{}).DialContext(ctx, network, address)
		client.mu.Lock()
		defer client.mu.Unlock()
		client.connections = append(client.connections, connection)
		return connection, err
	}
	client.Client = &http.Client{Transport: trusting}
	return client
}

func (client *breakableClient) cutConnections() {
	client.mu.Lock()
	defer client.mu.Unlock()
	for _, connection := range client.connections {
		_ = connection.Close()
	}
}

func TestACutConnectionInTheMiddleOfAProgramInstallsNothing(t *testing.T) {
	t.Parallel()
	program := buildFakeLlamaServer(t)
	for protocol, reason := range map[string]string{"HTTP/1.1": "unexpected EOF", "HTTP/2.0": "client disconnected"} {
		t.Run(protocol, func(t *testing.T) {
			node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
			admin := node.as(t, testAdminToken)
			admin.enable()
			kept := admin.install("kept", program)
			encrypted := httptest.NewUnstartedServer(node.server.Config.Handler)
			encrypted.EnableHTTP2 = protocol == "HTTP/2.0"
			encrypted.StartTLS()
			t.Cleanup(encrypted.Close)

			client := newBreakableClient(encrypted)
			sent, content := io.Pipe()
			t.Cleanup(func() { _ = content.Close() })
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, encrypted.URL+backendruntimes.SitePath+"/llama-server/upload?filename=llama-server&label=cut", sent)
			if err != nil {
				t.Fatal(err)
			}
			request.ContentLength = int64(len(program))
			request.Header.Set("Authorization", "Bearer "+testAdminToken)
			ended := make(chan error, 1)
			go func() {
				response, err := client.Do(request)
				if err == nil {
					_ = response.Body.Close()
				}
				ended <- err
			}()
			if _, err := content.Write(program[:len(program)/2]); err != nil {
				t.Fatal(err)
			}
			admin.awaitReceivedBetween(len(program)/4, len(program)/2)
			client.cutConnections()

			operation := admin.finishedOperation()
			if operation.State != "failed" || !strings.Contains(operation.Error, "receive the backend file") || !strings.Contains(operation.Error, reason) {
				t.Errorf("operation = %+v, want a failure because of %q", operation, reason)
			}
			_ = content.Close()
			if err := <-ended; err == nil {
				t.Error("the client got an answer over a cut connection")
			}
			if installations := admin.llama().Installations; len(installations) != 1 || installations[0].ID != kept {
				t.Errorf("installations = %+v, want only %s", installations, kept)
			}
			if staged := node.filesIn(t, ".staging"); len(staged) > 0 {
				t.Errorf("files left behind: %v", staged)
			}
		})
	}
}
