package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const koboldSingleSlotJobPath = "/sdcpp/v1/jobs/job_koboldcpp"

type singleSlotKoboldJobs struct {
	mu          sync.Mutex
	submissions int
	lastJob     string
	polls       atomic.Int32
	cancels     atomic.Int32
}

func (jobs *singleSlotKoboldJobs) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/sdcpp/v1/img_gen":
			jobs.submit(w)
		case r.Method == http.MethodGet && r.URL.Path == koboldSingleSlotJobPath:
			jobs.polls.Add(1)
			jobs.mu.Lock()
			_, _ = w.Write([]byte(jobs.lastJob))
			jobs.mu.Unlock()
		case r.Method == http.MethodPost && r.URL.Path == koboldSingleSlotJobPath+"/cancel":
			jobs.cancels.Add(1)
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"Job not found","code":"job_not_found"}`))
		default:
			t.Errorf("unexpected KoboldCpp request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}
}

func (jobs *singleSlotKoboldJobs) submit(w http.ResponseWriter) {
	jobs.mu.Lock()
	jobs.submissions++
	created := 1700000000000 + jobs.submissions
	jobs.lastJob = fmt.Sprintf(`{"id":"job_koboldcpp","kind":"img_gen","status":"completed","created":%d,"started":%d,"completed":%d,"queue_position":0,"result":{"output_format":"png","images":[{"index":0,"b64_json":"image-%d"}]},"error":null}`, created, created, created+1, jobs.submissions)
	jobs.mu.Unlock()
	w.WriteHeader(http.StatusAccepted)
	_, _ = fmt.Fprintf(w, `{"id":"job_koboldcpp","kind":"img_gen","status":"completed","created":%d,"poll_url":"/sdcpp/v1/jobs/job_koboldcpp"}`, created)
}

func (jobs *singleSlotKoboldJobs) replaceLastJob(content string) {
	jobs.mu.Lock()
	jobs.lastJob = content
	jobs.mu.Unlock()
}

type koboldJobSubmission struct {
	ID      string `json:"id"`
	PollURL string `json:"poll_url"`
}

func newKoboldJobAliasService(t *testing.T) (*Service, *singleSlotKoboldJobs) {
	t.Helper()
	jobs := &singleSlotKoboldJobs{}
	service, _ := newTestServiceWithConfigContents(t, jobs.handler(t), map[string]string{
		"image": `{"nomodel":true,"sdmodel":"C:\\models\\dream.safetensors"}`,
	})
	return service, jobs
}

func submitKoboldImageJob(t *testing.T, service *Service) koboldJobSubmission {
	t.Helper()
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, modelJSONRequest("/sdcpp/v1/img_gen", `{"model":"image-dream","prompt":"cat"}`, "image-dream"))
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("img_gen status %d body %s", recorder.Code, recorder.Body.String())
	}
	var submission koboldJobSubmission
	if err := json.Unmarshal(recorder.Body.Bytes(), &submission); err != nil {
		t.Fatalf("img_gen body %s: %v", recorder.Body.String(), err)
	}
	return submission
}

func serveKoboldJobRequest(service *Service, method string, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder
}

func requireKoboldJobNotFound(t *testing.T, recorder *httptest.ResponseRecorder, step string) {
	t.Helper()
	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "job_not_found") {
		t.Fatalf("%s: status %d body %s, want 404 job_not_found", step, recorder.Code, bodyExcerpt(recorder))
	}
	if strings.Contains(recorder.Body.String(), "b64_json") {
		t.Fatalf("%s: a replaced job leaked an image: %s", step, bodyExcerpt(recorder))
	}
}

func bodyExcerpt(recorder *httptest.ResponseRecorder) string {
	const excerptBytes = 300
	body := recorder.Body.String()
	if len(body) > excerptBytes {
		return body[:excerptBytes] + "..."
	}
	return body
}

func TestKoboldImageJobsGetDistinctRouterAliases(t *testing.T) {
	service, _ := newKoboldJobAliasService(t)
	first := submitKoboldImageJob(t, service)
	second := submitKoboldImageJob(t, service)
	for _, submission := range []koboldJobSubmission{first, second} {
		if !strings.HasPrefix(submission.ID, "kcpp-") || submission.PollURL != "/sdcpp/v1/jobs/"+submission.ID {
			t.Fatalf("submission was not aliased: %#v", submission)
		}
	}
	if first.ID == second.ID {
		t.Fatalf("two KoboldCpp jobs share the alias %q", first.ID)
	}
}

func TestReplacedKoboldImageJobIsNotFound(t *testing.T) {
	service, _ := newKoboldJobAliasService(t)
	first := submitKoboldImageJob(t, service)
	submitKoboldImageJob(t, service)
	requireKoboldJobNotFound(t, serveKoboldJobRequest(service, http.MethodGet, first.PollURL), "poll replaced job")
}

func TestLatestKoboldImageJobPollsUnderItsAlias(t *testing.T) {
	service, _ := newKoboldJobAliasService(t)
	submitKoboldImageJob(t, service)
	second := submitKoboldImageJob(t, service)
	recorder := serveKoboldJobRequest(service, http.MethodGet, second.PollURL)
	if recorder.Code != http.StatusOK {
		t.Fatalf("poll status %d body %s", recorder.Code, recorder.Body.String())
	}
	var job struct {
		ID     string `json:"id"`
		Result struct {
			Images []struct {
				Data string `json:"b64_json"`
			} `json:"images"`
		} `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &job); err != nil {
		t.Fatalf("poll body %s: %v", recorder.Body.String(), err)
	}
	if job.ID != second.ID || len(job.Result.Images) != 1 || job.Result.Images[0].Data != "image-2" {
		t.Fatalf("poll returned %s, want alias %q with image-2", recorder.Body.String(), second.ID)
	}
}

func TestKoboldImageJobCancelNeverReachesKoboldCpp(t *testing.T) {
	service, jobs := newKoboldJobAliasService(t)
	submission := submitKoboldImageJob(t, service)
	requireKoboldJobNotFound(t, serveKoboldJobRequest(service, http.MethodPost, submission.PollURL+"/cancel"), "cancel finished job")
	if jobs.cancels.Load() != 0 {
		t.Fatalf("an alias cancel reached KoboldCpp, where it cancels whichever job is running")
	}
}

func TestRawKoboldJobIDIsNotFound(t *testing.T) {
	service, jobs := newKoboldJobAliasService(t)
	submitKoboldImageJob(t, service)
	requireKoboldJobNotFound(t, serveKoboldJobRequest(service, http.MethodGet, koboldSingleSlotJobPath), "raw poll")
	requireKoboldJobNotFound(t, serveKoboldJobRequest(service, http.MethodPost, koboldSingleSlotJobPath+"/cancel"), "raw cancel")
	if jobs.polls.Load() != 0 || jobs.cancels.Load() != 0 {
		t.Fatalf("raw job id reached KoboldCpp: polls=%d cancels=%d", jobs.polls.Load(), jobs.cancels.Load())
	}
}

func TestRawKoboldJobCancelWithStreamedBodyNeverReachesKoboldCpp(t *testing.T) {
	service, jobs := newKoboldJobAliasService(t)
	useTinyTransportLimits(service)
	request := modelJSONRequest(koboldSingleSlotJobPath+"/cancel", `{"reason":"`+strings.Repeat("x", 64)+`"}`, "image-dream")
	recorder := httptest.NewRecorder()
	service.ServeHTTP(recorder, request)
	if recorder.Code < http.StatusBadRequest || jobs.cancels.Load() != 0 {
		t.Fatalf("streamed raw cancel: status %d cancels %d body %s", recorder.Code, jobs.cancels.Load(), bodyExcerpt(recorder))
	}
}

func TestKoboldImageJobWithCreatedBeyondPrefixIsNotFound(t *testing.T) {
	service, jobs := newKoboldJobAliasService(t)
	submission := submitKoboldImageJob(t, service)
	largeImage := strings.Repeat("A", koboldJobCreatedPrefixLimit)
	jobs.replaceLastJob(`{"id":"job_koboldcpp","result":{"images":[{"b64_json":"` + largeImage + `"}]},"created":1700000000001}`)
	requireKoboldJobNotFound(t, serveKoboldJobRequest(service, http.MethodGet, submission.PollURL), "created after large result")
}
