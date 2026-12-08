package proxy

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStreamedImgGenArrivesWithoutModel(t *testing.T) {
	received := make(chan []byte, 1)
	imageHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/sdcpp/v1/img_gen" {
			body, _ := io.ReadAll(r.Body)
			received <- body
			_, _ = w.Write([]byte(`{"job_id":"job-a"}`))
			return
		}
		_, _ = w.Write([]byte(`[{"model_name":"ready"}]`))
	})
	service, _, _ := newSplitTestServiceWithConfigContents(t, http.NotFoundHandler(), imageHandler, map[string]string{
		"first": `{"nomodel":true,"sdmodel":"C:\\models\\first.safetensors"}`,
	})
	useTinyTransportLimits(service)
	prompt := strings.Repeat("a large prompt ", 64)
	body := `{"prompt":"` + prompt + `","model":{"recipe":"nucleus","models":{"dit":"a.gguf"}},"steps":4}`
	expectProxyStatus(t, service, modelJSONRequest("/sdcpp/v1/img_gen", body, "first-first"), http.StatusOK, "streamed job")
	assertJSONObject(t, <-received, map[string]any{"prompt": prompt, "steps": 4.0})
}
