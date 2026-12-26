package cluster

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type watchedContent struct {
	io.Reader
	wasRead bool
}

func (content *watchedContent) Read(buffer []byte) (int, error) {
	content.wasRead = true
	return content.Reader.Read(buffer)
}

func sendUpload(t *testing.T, node http.Handler, controlTimeout time.Duration, content io.Reader, size int64) (RawResponse, error) {
	t.Helper()
	server := httptest.NewServer(node)
	t.Cleanup(server.Close)
	client := NewClientWithTimeout("secret", controlTimeout, server.URL)
	return client.SendStream(t.Context(), http.MethodPut, server.URL, "/upload?filename=a.zip", StreamedBody{Content: content, SizeBytes: size})
}

func TestAnUploadOutlastsTheControlTimeout(t *testing.T) {
	reader, writer := io.Pipe()
	go func() {
		for range 5 {
			time.Sleep(20 * time.Millisecond)
			_, _ = io.WriteString(writer, "x")
		}
		_ = writer.Close()
	}()
	var received, announced int64
	response, err := sendUpload(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		announced = r.ContentLength
		received, _ = io.Copy(io.Discard, r.Body)
		if r.Header.Get("Authorization") != "Bearer secret" || r.URL.Query().Get("filename") != "a.zip" {
			http.Error(w, "wrong request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}), 25*time.Millisecond, reader, 5)
	if err != nil || response.StatusCode != http.StatusAccepted || received != 5 || announced != 5 {
		t.Fatalf("response = %+v, received %d of %d, err = %v", response, received, announced, err)
	}
}

func TestAnUploadThatTheNodeRefusesIsNotSent(t *testing.T) {
	content := &watchedContent{Reader: strings.NewReader("data")}
	_, err := sendUpload(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":{"type":"backend_management_locked","message":"locked"}}`)
	}), time.Minute, content, 4)
	var remote *RemoteError
	if !errors.As(err, &remote) || remote.StatusCode != http.StatusConflict || remote.Type != "backend_management_locked" {
		t.Fatalf("err = %v", err)
	}
	if content.wasRead {
		t.Fatal("the file was sent although the node refused it")
	}
}

func TestAnUploadDoesNotFollowRedirects(t *testing.T) {
	content := &watchedContent{Reader: strings.NewReader("data")}
	_, err := sendUpload(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/upload" {
			t.Errorf("the upload followed a redirect to %s", r.URL.Path)
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}), time.Minute, content, 4)
	var remote *RemoteError
	if !errors.As(err, &remote) || remote.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("err = %v", err)
	}
}
