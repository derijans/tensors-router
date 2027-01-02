package vllmconvert

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tensors-router/internal/cluster"
	"tensors-router/internal/downloader"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

const (
	testNode   = "node-a"
	testCommit = "0123456789abcdef0123456789abcdef01234567"
	treeDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testToken  = "hf_verysecrettoken"
)

type fakeVLLM struct {
	vllm.Service
	state vllm.State
}

func (service *fakeVLLM) State(context.Context) vllm.State { return service.state }

func vllmFor(device string, pluginVersion string) *fakeVLLM {
	return &fakeVLLM{state: vllm.State{LifecycleState: vllm.LifecycleReady, InstallDevice: device, GGUFPluginVersion: pluginVersion}}
}

type fakeDownloader struct {
	downloader.Service
	mu         sync.Mutex
	files      map[string]string
	commit     string
	storage    string
	freeBytes  int64
	jobs       map[string]*downloader.DownloadJob
	created    []downloader.CreateJobRequest
	cancelled  []string
	complete   *downloader.CompleteSnapshot
	createFail error
}

func newFakeDownloader(storage string, config string) *fakeDownloader {
	return &fakeDownloader{
		commit: testCommit, storage: storage, freeBytes: 1 << 40, jobs: map[string]*downloader.DownloadJob{},
		files: map[string]string{"config.json": config, "tokenizer.json": `{"a":1}`, "tokenizer_config.json": `{"chat_template":"x"}`, "model.safetensors": "weights", "modeling.py": "code"},
	}
}

func (fake *fakeDownloader) Capability() downloader.Capability {
	return downloader.Capability{Available: true, StorageRoot: fake.storage, FreeBytes: fake.freeBytes}
}

func (fake *fakeDownloader) Repository(_ context.Context, request downloader.RepositoryRequest) (downloader.RepositoryDetails, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	commit := fake.commit
	if request.Revision != "" && request.Revision != "main" {
		commit = request.Revision
	}
	details := downloader.RepositoryDetails{Repository: request.Repository, Revision: request.Revision, Commit: commit}
	for name, content := range fake.files {
		details.Files = append(details.Files, downloader.File{Path: name, Size: int64(len(content))})
	}
	return details, nil
}

func (fake *fakeDownloader) FetchFiles(_ context.Context, request downloader.FileFetchRequest) ([]downloader.File, error) {
	for _, name := range request.Names {
		if content, found := fake.files[name]; found {
			if err := os.WriteFile(filepath.Join(request.Folder, name), []byte(content), 0o600); err != nil {
				return nil, err
			}
		}
	}
	return nil, nil
}

func (fake *fakeDownloader) QuantizedFrom(_ context.Context, repository string) (string, error) {
	if repository == "someone/Qwen3-GGUF" {
		return "Qwen/Qwen3-8B", nil
	}
	return "", nil
}

func (fake *fakeDownloader) CompleteSnapshot(context.Context, downloader.RepositoryRequest) (downloader.CompleteSnapshot, bool, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.complete == nil {
		return downloader.CompleteSnapshot{}, false, nil
	}
	return *fake.complete, true, nil
}

func (fake *fakeDownloader) CreateJob(_ context.Context, request downloader.CreateJobRequest) (downloader.DownloadJob, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.createFail != nil {
		return downloader.DownloadJob{}, fake.createFail
	}
	fake.created = append(fake.created, request)
	job := &downloader.DownloadJob{ID: "job-1", Repository: request.Repository, Commit: request.Revision, State: downloader.JobRunning, TotalBytes: 100, CompletedBytes: 40}
	fake.jobs[job.ID] = job
	return *job, nil
}

func (fake *fakeDownloader) Job(id string) (downloader.DownloadJob, bool, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	job, found := fake.jobs[id]
	if !found {
		return downloader.DownloadJob{}, false, nil
	}
	return *job, true, nil
}

func (fake *fakeDownloader) Cancel(id string) (downloader.DownloadJob, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.cancelled = append(fake.cancelled, id)
	return downloader.DownloadJob{}, nil
}

func (fake *fakeDownloader) setJob(state downloader.JobState, digest string) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.jobs["job-1"].State, fake.jobs["job-1"].TreeSHA256 = state, digest
}

func (fake *fakeDownloader) createdJobs() []downloader.CreateJobRequest {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return append([]downloader.CreateJobRequest{}, fake.created...)
}

type fakeDeps struct {
	configDir string
	slave     bool
	nodeURLs  map[string]string
	client    *cluster.Client
	origin    string
}

func (deps *fakeDeps) SiteControlAllowed() bool { return !deps.slave }
func (deps *fakeDeps) ManagedByMaster() bool    { return deps.slave }
func (deps *fakeDeps) NodeID() string           { return testNode }
func (deps *fakeDeps) RemoteNodeURL(nodeID string) (string, bool) {
	nodeURL, known := deps.nodeURLs[nodeID]
	return nodeURL, known
}
func (deps *fakeDeps) ClusterClient() *cluster.Client                    { return deps.client }
func (deps *fakeDeps) DefaultBackendMode() string                        { return "kobold" }
func (deps *fakeDeps) RemoteConfigCreated(context.Context, string) error { return nil }
func (deps *fakeDeps) OriginOfModelFile(string) string                   { return deps.origin }
func (deps *fakeDeps) SystemMemory(context.Context) (SystemMemory, bool) {
	return SystemMemory{TotalMB: 16384, FreeMB: 12288}, true
}
func (deps *fakeDeps) HashModelFile(path string) (string, error) {
	digest, _, err := downloader.SHA256File(path)
	return digest, err
}

func (deps *fakeDeps) ReadConfig(id string) (ConfigFile, error) {
	content, err := os.ReadFile(filepath.Join(deps.configDir, id+".kcpps"))
	if err != nil {
		return ConfigFile{}, ErrConfigNotFound
	}
	return ConfigFile{ID: id, Content: content}, nil
}

func (deps *fakeDeps) TakenNames() ([]string, error) {
	files, err := filepath.Glob(filepath.Join(deps.configDir, "*.kcpps"))
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(file), ".kcpps"))
	}
	return names, err
}

func (deps *fakeDeps) CreateConfig(name string, content []byte) error {
	if _, err := vllm.ParseModelConfig(content); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(deps.configDir, name+".kcpps"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	return errors.Join(err, file.Close())
}

func ggufFile(t *testing.T, folder string, name string, architecture string, layers uint32) string {
	t.Helper()
	var header bytes.Buffer
	write := func(values ...any) {
		for _, value := range values {
			if text, isText := value.(string); isText {
				_ = binary.Write(&header, binary.LittleEndian, uint64(len(text)))
				header.WriteString(text)
				continue
			}
			_ = binary.Write(&header, binary.LittleEndian, value)
		}
	}
	const textType, numberType = uint32(8), uint32(4)
	header.WriteString("GGUF")
	write(uint32(3), uint64(0), uint64(2), "general.architecture", textType, architecture, architecture+".block_count", numberType, layers)
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, append(header.Bytes(), name...), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type harness struct {
	t          *testing.T
	deps       *fakeDeps
	vllm       *fakeVLLM
	downloader *fakeDownloader
	dataDir    string
	models     string
	logs       *lockedBuffer
	component  *Component
	server     *httptest.Server
}

type lockedBuffer struct {
	mu      sync.Mutex
	content bytes.Buffer
}

func (buffer *lockedBuffer) Write(content []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.content.Write(content)
}

func (buffer *lockedBuffer) String() string {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.content.String()
}

const smallQwenConfig = `{"architectures":["Qwen3ForCausalLM"],"model_type":"qwen3","num_hidden_layers":2,"max_position_embeddings":4096}`

func newHarness(t *testing.T, service *fakeVLLM) *harness {
	t.Helper()
	root := t.TempDir()
	harness := &harness{t: t, vllm: service, dataDir: filepath.Join(root, "vllm"), models: filepath.Join(root, "models"), logs: &lockedBuffer{}}
	harness.deps = &fakeDeps{configDir: filepath.Join(root, "configs")}
	for _, folder := range []string{harness.models, harness.deps.configDir} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	harness.downloader = newFakeDownloader(filepath.Join(root, "storage"), smallQwenConfig)
	harness.start()
	t.Cleanup(harness.stop)
	return harness
}

func (harness *harness) start() {
	harness.component = New(harness.deps, Options{DataDir: harness.dataDir, VLLM: harness.vllm, Downloader: harness.downloader, PollInterval: 5 * time.Millisecond, RetryInterval: 20 * time.Millisecond}, log.New(harness.logs, "", 0))
	harness.component.Start()
	mux := http.NewServeMux()
	for _, route := range harness.component.Routes() {
		mux.HandleFunc(route.Method+" "+route.Path, route.Handler)
	}
	harness.server = httptest.NewServer(mux)
}

func (harness *harness) stop() {
	harness.server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := harness.component.Close(ctx); err != nil {
		harness.t.Error(err)
	}
}

func (harness *harness) writeConfig(id string, content string) {
	harness.t.Helper()
	if err := os.WriteFile(filepath.Join(harness.deps.configDir, id+".kcpps"), []byte(content), 0o600); err != nil {
		harness.t.Fatal(err)
	}
}

func (harness *harness) readConfig(id string) string {
	content, err := os.ReadFile(filepath.Join(harness.deps.configDir, id+".kcpps"))
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		harness.t.Fatal(err)
	}
	return string(content)
}

func (harness *harness) configFor(path string, more string) string {
	encoded, _ := json.Marshal(path)
	return `{"model_param":` + string(encoded) + more + `}`
}

type answer struct {
	status int
	code   string
	body   []byte
}

func (harness *harness) send(method string, path string, body io.Reader) answer {
	harness.t.Helper()
	request, err := http.NewRequest(method, harness.server.URL+path, body)
	if err != nil {
		harness.t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		harness.t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		harness.t.Fatal(err)
	}
	var problem struct {
		Error struct {
			Type string `json:"type"`
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(content, &problem)
	return answer{status: response.StatusCode, code: problem.Error.Type, body: content}
}

func (harness *harness) post(path string, request siteapi.VLLMConversionRequest, result any) answer {
	harness.t.Helper()
	if request.NodeID == "" {
		request.NodeID = testNode
	}
	content, err := json.Marshal(request)
	if err != nil {
		harness.t.Fatal(err)
	}
	received := harness.send(http.MethodPost, SitePath+path, bytes.NewReader(content))
	if result != nil {
		if received.status != http.StatusOK {
			harness.t.Fatalf("POST %s = %d %s", path, received.status, received.body)
		}
		if err := json.Unmarshal(received.body, result); err != nil {
			harness.t.Fatal(err)
		}
	}
	return received
}

func (harness *harness) preview(request siteapi.VLLMConversionRequest) siteapi.VLLMConversionPreview {
	harness.t.Helper()
	var preview siteapi.VLLMConversionPreview
	harness.post("/preview", request, &preview)
	return preview
}

func (harness *harness) uploadedDraft(files map[string]string) string {
	harness.t.Helper()
	var draft siteapi.VLLMConversionDraft
	harness.post("/drafts", siteapi.VLLMConversionRequest{}, &draft)
	for name, content := range files {
		if received := harness.upload(draft.ID, name, content); received.status != http.StatusOK {
			harness.t.Fatalf("upload %s = %d %s", name, received.status, received.body)
		}
	}
	return draft.ID
}

func (harness *harness) upload(draftID string, name string, content string) answer {
	harness.t.Helper()
	target := uploadTarget{nodeID: testNode, draftID: draftID, name: name}
	return harness.send(http.MethodPut, SitePath+uploadPath+target.query(), strings.NewReader(content))
}

func (harness *harness) waiting() []siteapi.VLLMWaitingConversion {
	harness.t.Helper()
	received := harness.send(http.MethodGet, SitePath+"/waiting?node_id="+testNode, nil)
	var waiting siteapi.VLLMWaitingConversions
	if err := json.Unmarshal(received.body, &waiting); err != nil {
		harness.t.Fatal(err)
	}
	return waiting.Conversions
}

func (harness *harness) eventually(what string, happened func() bool) {
	harness.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !happened() {
		if time.Now().After(deadline) {
			harness.t.Fatalf("%s did not happen; log:\n%s", what, harness.logs)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
