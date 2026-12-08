package proxy

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTranscriptionIsServedByTranscribeModelOnlyConfig(t *testing.T) {
	var transcriptions atomic.Int32
	service, backend := newTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/extra/version":
			_, _ = w.Write([]byte(`{"result":"KoboldCpp","transcribe":true}`))
		case "/v1/audio/transcriptions":
			transcriptions.Add(1)
			_, _ = w.Write([]byte(`{"text":"hello"}`))
		default:
			t.Errorf("unexpected backend path %s", r.URL.Path)
		}
	}), map[string]string{
		"asr": `{"transcribemodel":"qwen3-asr.gguf"}`,
	})

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "sample.wav")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write(testWAVBytes())
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", bytes.NewReader(body.Bytes()))
	request.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || transcriptions.Load() != 1 {
		t.Fatalf("transcribemodel config did not serve transcription: status=%d transcriptions=%d body=%s", recorder.Code, transcriptions.Load(), recorder.Body.String())
	}
	if backend.lastReload != "asr.kcpps" {
		t.Fatalf("expected the transcription config to load, got %q", backend.lastReload)
	}
}
