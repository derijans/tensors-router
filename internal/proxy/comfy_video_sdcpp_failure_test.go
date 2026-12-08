package proxy

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tensors-router/internal/catalog"
)

func TestSDCPPVideoJobFailureKeepsSDServerMessage(t *testing.T) {
	imageHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == sdcppVideoJobPathPrefix+"job-a" {
			_, _ = w.Write([]byte(`{"id":"job-a","status":"failed","error":{"code":"generation_failed","message":"out of memory"}}`))
			return
		}
		_, _ = w.Write([]byte(`[{"model_name":"ready"}]`))
	})
	service, _, _ := newSplitTestServiceWithConfigContents(t, http.NotFoundHandler(), imageHandler, map[string]string{
		"first": `{"nomodel":true,"sdmodel":"C:/models/first.safetensors"}`,
	})
	_, err := service.pollSDCPPVideoJob(context.Background(), catalog.Model{ImageID: "first-first", Filename: "first.kcpps"}, "job-a")
	if err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Fatalf("failed video job error %v lost sd-server's message", err)
	}
}

func TestSDCPPJobFailureMessage(t *testing.T) {
	for name, testCase := range map[string]struct {
		status map[string]any
		want   string
	}{
		"object with message": {map[string]any{"error": map[string]any{"code": "generation_failed", "message": "out of memory"}}, "out of memory"},
		"object with code":    {map[string]any{"error": map[string]any{"code": "cancelled_by_client"}}, "cancelled_by_client"},
		"string":              {map[string]any{"error": "legacy failure"}, "legacy failure"},
		"absent":              {map[string]any{}, ""},
	} {
		if got := sdcppJobFailureMessage(testCase.status); got != testCase.want {
			t.Errorf("%s: message = %q, want %q", name, got, testCase.want)
		}
	}
}
