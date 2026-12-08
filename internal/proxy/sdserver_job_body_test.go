package proxy

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
)

func TestSDServerJobBodyRemovesStringModel(t *testing.T) {
	body, err := sdServerJobBody("/sdcpp/v1/img_gen", BackendModeLlamaSDCPP, []byte(`{"model":"image-local","prompt":"cat","steps":4}`))
	if err != nil {
		t.Fatal(err)
	}
	assertJSONObject(t, body, map[string]any{"prompt": "cat", "steps": 4.0})
}

func TestSDServerJobBodyRefusesModelSelectionObject(t *testing.T) {
	_, err := sdServerJobBody("/sdcpp/v1/vid_gen", BackendModeLlamaSDCPP, []byte(`{"model":{"recipe":"nucleus","models":{}},"prompt":"cat"}`))
	if !errors.Is(err, errSDServerModelSelection) {
		t.Fatalf("object model was not refused: %v", err)
	}
}

func TestSDServerJobBodyLeavesOtherRequestsAlone(t *testing.T) {
	original := []byte(`{"model":"image-local","prompt":"cat"}`)
	for name, testCase := range map[string]struct {
		path string
		mode string
	}{
		"openai images":  {"/v1/images/generations", BackendModeLlamaSDCPP},
		"kobold backend": {"/sdcpp/v1/img_gen", BackendModeKobold},
	} {
		body, err := sdServerJobBody(testCase.path, testCase.mode, original)
		if err != nil || string(body) != string(original) {
			t.Fatalf("%s body changed to %s (err %v)", name, body, err)
		}
	}
}

func TestSDServerJobBodyWithoutModelIsUnchanged(t *testing.T) {
	original := []byte(`{"prompt":"cat"}`)
	body, err := sdServerJobBody("/sdcpp/v1/img_gen", BackendModeLlamaSDCPP, original)
	if err != nil || string(body) != string(original) {
		t.Fatalf("body without model changed to %s (err %v)", body, err)
	}
}

func TestBufferedImgGenForwardsWithoutStringModel(t *testing.T) {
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
	expectProxyStatus(t, service, modelJSONRequest("/sdcpp/v1/img_gen", `{"model":"first-first","prompt":"cat"}`, ""), http.StatusOK, "string model")
	assertJSONObject(t, <-received, map[string]any{"prompt": "cat"})
}

func assertJSONObject(t *testing.T, body []byte, want map[string]any) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body %s is not JSON: %v", body, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %s, want %#v", body, want)
	}
}
