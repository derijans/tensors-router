package backendmanagement

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendrelease"
)

func readDownload(t *testing.T, longestPause time.Duration, size int64, answer http.HandlerFunc) (string, error) {
	t.Helper()
	server := httptest.NewTLSServer(answer)
	defer server.Close()
	content, err := downloads{client: server.Client(), longestPause: longestPause}.open(t.Context(), backendrelease.Asset{Name: "llama.zip", URL: server.URL + "/llama.zip", Size: size})
	if err != nil {
		return "", err
	}
	defer content.Close()
	received, err := io.ReadAll(content)
	return string(received), err
}

func sendSlowly(pieces int, pause time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		for range pieces {
			_, _ = writer.Write([]byte("x"))
			_ = http.NewResponseController(writer).Flush()
			select {
			case <-request.Context().Done():
				return
			case <-time.After(pause):
			}
		}
	}
}

func TestADownloadStopsOnlyWhenNoDataArrives(t *testing.T) {
	const longestPause = 400 * time.Millisecond
	if received, err := readDownload(t, longestPause, 0, sendSlowly(12, 60*time.Millisecond)); err != nil || received != strings.Repeat("x", 12) {
		t.Fatalf("a slow download that takes longer than the pause = %q (%v)", received, err)
	}
	if _, err := readDownload(t, longestPause, 0, sendSlowly(2, time.Minute)); !errors.Is(err, errDownloadStalled) {
		t.Fatalf("a stalled download = %v", err)
	}
}

type endingWhenCancelled struct{ cancelled <-chan struct{} }

func (body endingWhenCancelled) Read([]byte) (int, error) {
	<-body.cancelled
	return 0, io.EOF
}

func (endingWhenCancelled) Close() error { return nil }

type answerEndingWhenCancelled struct{}

func (answerEndingWhenCancelled) RoundTrip(request *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: endingWhenCancelled{request.Context().Done()}, Request: request}, nil
}

func TestAStalledDownloadIsNotCompleteWhenItsAnswerEndsRegularly(t *testing.T) {
	source := downloads{client: &http.Client{Transport: answerEndingWhenCancelled{}}, longestPause: time.Millisecond}
	content, err := source.open(t.Context(), backendrelease.Asset{Name: "llama.zip", URL: "https://example.com/llama.zip"})
	if err != nil {
		t.Fatal(err)
	}
	defer content.Close()
	if _, err := io.ReadAll(content); !errors.Is(err, errDownloadStalled) {
		t.Fatalf("a stalled download = %v", err)
	}
}

func TestDownloadsThatAreNotWhatWasPublished(t *testing.T) {
	announce := func(length int64) http.HandlerFunc {
		return func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Length", strconv.FormatInt(length, 10))
		}
	}
	for name, test := range map[string]struct {
		size    int64
		answer  http.HandlerFunc
		refusal string
	}{
		"other size": {10, announce(11), "instead of the published 10"},
		"too large":  {0, announce(MaximumPayloadBytes + 1), "larger than the allowed 8 GiB"},
		"removed":    {10, http.NotFound, "no longer there"},
		"error page": {10, func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusBadGateway) }, "status 502"},
		"partial":    {10, func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusPartialContent) }, "status 206"},
	} {
		if _, err := readDownload(t, time.Minute, test.size, test.answer); err == nil || !strings.Contains(err.Error(), test.refusal) {
			t.Errorf("%s = %v, want %q", name, err, test.refusal)
		}
	}
}

func TestDownloadErrorsDoNotRepeatRedirectParameters(t *testing.T) {
	_, err := readDownload(t, time.Minute, 0, func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "https://127.0.0.1:1/file?signature=secret", http.StatusFound)
	})
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("got %v", err)
	}
}
