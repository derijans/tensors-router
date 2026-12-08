package proxy

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"tensors-router/internal/openai"
)

const comfyControlVideoPromptBody = `{"prompt":{
	"1":{"class_type":"VHS_LoadVideo","inputs":{"video":"pose.mp4"}},
	"2":{"class_type":"LoadVideo","inputs":{"file":"style.webm"}},
	"3":{"class_type":"CLIPTextEncode","inputs":{"text":"a dancer"}},
	"4":{"class_type":"CLIPTextEncode","inputs":{"text":"blurry"}},
	"5":{"class_type":"WanVaceToVideo","inputs":{"control_video":["1",0],"length":33}},
	"6":{"class_type":"KSampler","inputs":{"seed":1,"steps":4,"cfg":5.0,"positive":["3",0],"negative":["4",0]}}
}}`

var comfyControlVideoUploads = []struct{ filename, contentType, content string }{
	{"pose.mp4", "application/octet-stream", "pose-video"},
	{"style.webm", "video/webm", "style-video"},
}

func uploadComfyControlVideos(t *testing.T, service *Service) {
	t.Helper()
	for _, upload := range comfyControlVideoUploads {
		recorder := httptest.NewRecorder()
		service.ServeHTTP(recorder, uploadMediaRequest(t, upload.filename, upload.contentType, []byte(upload.content)))
		if recorder.Code != http.StatusOK {
			t.Fatalf("upload %s status=%d body=%s", upload.filename, recorder.Code, recorder.Body.String())
		}
	}
}

func TestComfyVideoSDCPPSendsUploadedVideosAsControlAndReferenceVideos(t *testing.T) {
	tool := requireFFmpegTool(t)
	aviBase64 := base64.StdEncoding.EncodeToString(synthTestAVI(t))
	var mutex sync.Mutex
	var submitted struct {
		ControlVideo string   `json:"control_video"`
		RefVideos    []string `json:"ref_videos"`
	}
	service, _, _ := newSplitTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("text backend should not receive a comfy request, got %s", r.URL.Path)
	}), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/sdapi/v1/sd-models":
			_, _ = w.Write([]byte(`[{"model_name":"ready"}]`))
		case r.URL.Path == sdcppVideoSubmitPath:
			raw, _ := io.ReadAll(r.Body)
			mutex.Lock()
			err := json.Unmarshal(raw, &submitted)
			mutex.Unlock()
			if err != nil {
				t.Errorf("vid_gen body is not JSON: %v", err)
			}
			_, _ = w.Write([]byte(`{"id":"sd-job-1","kind":"vid_gen","status":"queued"}`))
		case strings.HasPrefix(r.URL.Path, sdcppVideoJobPathPrefix):
			_, _ = w.Write([]byte(`{"id":"sd-job-1","status":"completed","result":{"b64_json":"` + aviBase64 + `"}}`))
		default:
			t.Errorf("unexpected image backend path %s", r.URL.Path)
		}
	}), map[string]string{
		"image": `{"backend_mode":"llama_sdcpp","nomodel":true,"sddiffusionmodel":"C:\\models\\wan-vace.safetensors"}`,
	})
	service.ffmpeg = tool
	warmUpActiveImageModel(t, service, "image-wan-vace")
	uploadComfyControlVideos(t, service)

	pollComfyHistoryUntilComplete(t, service, submitComfyPrompt(t, service, comfyControlVideoPromptBody))

	mutex.Lock()
	defer mutex.Unlock()
	if want := "data:video/mp4;base64," + b64("pose-video"); submitted.ControlVideo != want {
		t.Fatalf("control_video = %q, want %q", submitted.ControlVideo, want)
	}
	if want := []string{"data:video/webm;base64," + b64("style-video")}; !slices.Equal(submitted.RefVideos, want) {
		t.Fatalf("ref_videos = %v, want %v", submitted.RefVideos, want)
	}
}

func TestComfyVideoKoboldRefusesVideoUploadsBeforeGenerating(t *testing.T) {
	tool := requireFFmpegTool(t)
	service, _ := newTestServiceWithConfigContents(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/upload/image" {
			t.Errorf("koboldcpp must not be asked to generate a workflow with video uploads, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"kcpp_img2img.jpg","subfolder":"","type":"input"}`))
	}), map[string]string{
		"image": `{"nomodel":true,"sdmodel":"C:\\models\\minimax.safetensors"}`,
	})
	service.ffmpeg = tool
	warmUpActiveImageModel(t, service, "image-minimax")
	uploadComfyControlVideos(t, service)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/prompt", strings.NewReader(comfyControlVideoPromptBody))
	request.Header.Set("Content-Type", "application/json")
	service.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 body=%s", recorder.Code, recorder.Body.String())
	}
	var response openai.ErrorBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Error.Code != comfyUnsupportedMediaCode {
		t.Fatalf("error = %+v, want unsupported_media", response.Error)
	}
}

func TestComfyUploadContentTypeKeepsVideoTypes(t *testing.T) {
	cases := []struct{ declaredType, filename, want string }{
		{"video/webm", "clip.bin", "video/webm"},
		{"application/octet-stream", "clip.mp4", "video/mp4"},
		{"", "clip.MOV", "video/quicktime"},
		{"application/octet-stream", "clip.unknown", unknownComfyUploadType},
	}
	for _, test := range cases {
		if got := comfyUploadContentType(test.declaredType, test.filename); got != test.want {
			t.Errorf("comfyUploadContentType(%q, %q) = %q, want %q", test.declaredType, test.filename, got, test.want)
		}
	}
}
