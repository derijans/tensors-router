package transportbody

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

type readOutcome struct {
	received int
	err      error
}

func receiveSlowly(t *testing.T, pause time.Duration, send func(net.Conn)) (readOutcome, bool) {
	t.Helper()
	outcomes := make(chan readOutcome, 1)
	cancelledAfterwards := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := NewArrivingBody(w, r.Body, pause)
		defer body.Close()
		content, err := io.ReadAll(body)
		outcomes <- readOutcome{received: len(content), err: err}
		select {
		case <-r.Context().Done():
			cancelledAfterwards <- true
		case <-time.After(3 * pause):
			cancelledAfterwards <- false
		}
	}))
	t.Cleanup(server.Close)
	connection, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	send(connection)
	return <-outcomes, <-cancelledAfterwards
}

func announce(connection net.Conn, bytes int) {
	_, _ = io.WriteString(connection, "PUT / HTTP/1.1\r\nHost: test\r\nContent-Length: "+strconv.Itoa(bytes)+"\r\n\r\n")
}

func TestAnUploadThatStopsArrivingEnds(t *testing.T) {
	outcome, _ := receiveSlowly(t, 100*time.Millisecond, func(connection net.Conn) {
		announce(connection, 1000)
		_, _ = io.WriteString(connection, "only this")
	})
	if !errors.Is(outcome.err, ErrBodyStalled) || outcome.received != len("only this") {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestAStalledEncryptedUploadIsNotComplete(t *testing.T) {
	for protocol, http2 := range map[string]bool{"HTTP/1.1": false, "HTTP/2.0": true} {
		t.Run(protocol, func(t *testing.T) {
			outcomes := make(chan readOutcome, 1)
			protocols := make(chan string, 1)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				protocols <- r.Proto
				content, err := io.ReadAll(NewArrivingBody(w, r.Body, 100*time.Millisecond))
				outcomes <- readOutcome{received: len(content), err: err}
			}))
			server.EnableHTTP2 = http2
			server.StartTLS()
			t.Cleanup(server.Close)
			content, sender := io.Pipe()
			t.Cleanup(func() { _ = sender.Close() })
			go func() { _, _ = io.WriteString(sender, "only this") }()
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, server.URL, content)
			if err != nil {
				t.Fatal(err)
			}
			request.ContentLength = 1000
			if response, err := server.Client().Do(request); err == nil {
				_ = response.Body.Close()
			}
			if used := <-protocols; used != protocol {
				t.Fatalf("protocol = %s", used)
			}
			if outcome := <-outcomes; !errors.Is(outcome.err, ErrBodyStalled) || outcome.received != len("only this") {
				t.Fatalf("outcome = %+v", outcome)
			}
		})
	}
}

func TestASlowButSteadyUploadIsNotCutOff(t *testing.T) {
	const pieces = 10
	outcome, cancelled := receiveSlowly(t, 200*time.Millisecond, func(connection net.Conn) {
		announce(connection, pieces)
		for range pieces {
			time.Sleep(50 * time.Millisecond)
			_, _ = io.WriteString(connection, "x")
		}
	})
	if outcome.err != nil || outcome.received != pieces {
		t.Fatalf("outcome = %+v", outcome)
	}
	if cancelled {
		t.Fatal("the pause limit of the finished upload cancelled the request")
	}
}

func TestClosingAnUploadEndsAWaitingRead(t *testing.T) {
	started := time.Now()
	outcomes := make(chan readOutcome, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := NewArrivingBody(w, r.Body, time.Minute)
		time.AfterFunc(50*time.Millisecond, func() { _ = body.Close() })
		_, err := io.ReadAll(body)
		outcomes <- readOutcome{err: err}
	}))
	t.Cleanup(server.Close)
	connection, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	announce(connection, 1000)
	if outcome := <-outcomes; !errors.Is(outcome.err, ErrBodyInterrupted) || time.Since(started) > 10*time.Second {
		t.Fatalf("outcome = %+v after %s", outcome, time.Since(started))
	}
}

func TestAnUploadIsRefusedWhenItsPausesCannotBeLimited(t *testing.T) {
	body := NewArrivingBody(httptest.NewRecorder(), neverRead{t}, time.Minute)
	if _, err := io.ReadAll(body); !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("err = %v", err)
	}
}

type neverRead struct{ t *testing.T }

func (reader neverRead) Read([]byte) (int, error) {
	reader.t.Error("an upload without a pause limit was read")
	return 0, io.EOF
}
