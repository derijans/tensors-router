package transportbody

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func forwardUpload(t *testing.T, pause time.Duration, upstream http.HandlerFunc) (address string, outcome <-chan error) {
	t.Helper()
	next := httptest.NewServer(upstream)
	t.Cleanup(next.Close)
	outcomes := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := NewArrivingBody(w, r.Body, pause)
		defer body.Close()
		ctx, cancel := body.ForwardingContext(r.Context())
		defer cancel(nil)
		request, err := http.NewRequestWithContext(ctx, http.MethodPut, next.URL, body)
		if err != nil {
			outcomes <- err
			return
		}
		request.ContentLength = r.ContentLength
		response, err := next.Client().Do(request)
		if err == nil {
			_ = response.Body.Close()
		}
		outcomes <- err
	}))
	t.Cleanup(server.Close)
	return server.Listener.Addr().String(), outcomes
}

func dialForUpload(t *testing.T, address string) net.Conn {
	t.Helper()
	connection, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	return connection
}

func TestAForwardedUploadThatStopsArrivingSaysSo(t *testing.T) {
	address, outcome := forwardUpload(t, 100*time.Millisecond, func(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) })
	connection := dialForUpload(t, address)
	announce(connection, 1000)
	_, _ = io.WriteString(connection, "only this")
	if err := <-outcome; !errors.Is(err, ErrBodyStalled) {
		t.Fatalf("got %v, want the stalled upload as the reason", err)
	}
}

func TestAClientThatLeavesEndsTheForwardedRequest(t *testing.T) {
	received := make(chan struct{})
	address, outcome := forwardUpload(t, time.Minute, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(received)
		<-r.Context().Done()
	})
	connection := dialForUpload(t, address)
	announce(connection, 4)
	_, _ = io.WriteString(connection, "data")
	<-received
	_ = connection.Close()
	select {
	case err := <-outcome:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want a cancelled request", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the forwarded request goes on without its client")
	}
}
