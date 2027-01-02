package downloader

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const repositoryCommit = "0123456789abcdef0123456789abcdef01234567"

type repositoryServer struct {
	mu        sync.Mutex
	files     map[string]string
	extra     string
	requested []string
}

func gitBlobID(content string) string {
	digest := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(content), content)))
	return hex.EncodeToString(digest[:])
}

func (server *repositoryServer) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if name, isFile := strings.CutPrefix(request.URL.Path, "/owner/model/resolve/"+repositoryCommit+"/"); isFile {
		server.mu.Lock()
		server.requested = append(server.requested, name)
		server.mu.Unlock()
		_, _ = writer.Write([]byte(server.files[name]))
		return
	}
	siblings := make([]map[string]any, 0, len(server.files))
	for name, content := range server.files {
		siblings = append(siblings, map[string]any{"rfilename": name, "size": len(content), "blobId": gitBlobID(content)})
	}
	writer.Header().Set("Content-Type", "application/json")
	if server.extra != "" {
		_, _ = writer.Write([]byte(server.extra))
		return
	}
	_ = json.NewEncoder(writer).Encode(map[string]any{"id": "owner/model", "sha": repositoryCommit, "siblings": siblings})
}

func managerForRepository(t *testing.T, repository *repositoryServer) *Manager {
	t.Helper()
	server := httptest.NewServer(repository)
	t.Cleanup(server.Close)
	root := t.TempDir()
	manager, err := NewManager(Config{
		Storage:     StorageConfig{Root: filepath.Join(root, "models"), StateDir: filepath.Join(root, "state"), DatabasePath: filepath.Join(root, "state", "downloads.sqlite")},
		HuggingFace: HuggingFaceConfig{Endpoint: server.URL},
		Downloads:   DownloadsConfig{ConcurrentJobs: 1, ConcurrentFiles: 1, Timeout: 10 * time.Second, StallTimeout: 10 * time.Second},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	return manager
}

func TestOnlyTheWantedFilesAreFetched(t *testing.T) {
	repository := &repositoryServer{files: map[string]string{"config.json": "{}", "tokenizer.json": `{"a":1}`, "model.safetensors": "weights", "modeling.py": "code", "sub/config.json": "{}"}}
	folder := t.TempDir()

	files, err := managerForRepository(t, repository).FetchFiles(context.Background(), FileFetchRequest{
		Repository: "owner/model", Commit: repositoryCommit, Names: []string{"config.json", "tokenizer.json", "vocab.json"}, Folder: folder, MaximumFileBytes: 100, MaximumSetBytes: 100,
	})

	if err != nil || len(files) != 2 {
		t.Fatalf("files = %v, error = %v", files, err)
	}
	slices.Sort(repository.requested)
	if !slices.Equal(repository.requested, []string{"config.json", "tokenizer.json"}) {
		t.Fatalf("requested %v", repository.requested)
	}
	if content, err := os.ReadFile(filepath.Join(folder, "tokenizer.json")); err != nil || string(content) != `{"a":1}` {
		t.Fatalf("content = %q, error = %v", content, err)
	}
}

func TestFilesAreNotFetchedWithoutACommitOrOverTheLimit(t *testing.T) {
	repository := &repositoryServer{files: map[string]string{"config.json": "{}", "tokenizer.json": strings.Repeat("a", 90)}}
	manager := managerForRepository(t, repository)
	for name, request := range map[string]FileFetchRequest{
		"branch":    {Commit: "main", MaximumFileBytes: 100, MaximumSetBytes: 100},
		"file size": {Commit: repositoryCommit, MaximumFileBytes: 50, MaximumSetBytes: 100},
		"set size":  {Commit: repositoryCommit, MaximumFileBytes: 90, MaximumSetBytes: 91},
	} {
		request.Repository, request.Names, request.Folder = "owner/model", []string{"config.json", "tokenizer.json"}, t.TempDir()
		if _, err := manager.FetchFiles(context.Background(), request); err == nil {
			t.Errorf("%s: the files were fetched", name)
		}
	}
	if len(repository.requested) != 0 {
		t.Fatalf("requested %v", repository.requested)
	}
}

func TestOriginalIsTakenFromTheRepositoryAndOnlyIfItIsClear(t *testing.T) {
	for answer, want := range map[string]string{
		`{"baseModels":{"relation":"quantized","models":[{"id":"Qwen/Qwen3-8B"}]}}`:                  "Qwen/Qwen3-8B",
		`{"baseModels":{"relation":"merge","models":[{"id":"Qwen/Qwen3-8B"}]}}`:                      "",
		`{"baseModels":{"relation":"quantized","models":[{"id":"Qwen/Qwen3-8B"},{"id":"a/other"}]}}`: "",
		`{}`: "",
	} {
		original, err := managerForRepository(t, &repositoryServer{extra: answer}).QuantizedFrom(context.Background(), "owner/model")
		if err != nil || original != want {
			t.Errorf("%s: original %q, error %v", answer, original, err)
		}
	}
}

func TestCompleteSnapshotIsReusedButADamagedOneIsNot(t *testing.T) {
	repository := &repositoryServer{files: map[string]string{"config.json": "{}", "model.safetensors": "weights"}}
	manager := managerForRepository(t, repository)
	request := RepositoryRequest{Repository: "owner/model", Revision: repositoryCommit}
	if _, found, err := manager.CompleteSnapshot(context.Background(), request); found || err != nil {
		t.Fatalf("found a snapshot that does not exist, error %v", err)
	}
	for name, content := range repository.files {
		destination, err := snapshotDestinationPath(manager.config.Storage.Root, "owner/model", repositoryCommit, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	snapshot, found, err := manager.CompleteSnapshot(context.Background(), request)
	if err != nil || !found || len(snapshot.TreeSHA256) != 64 {
		t.Fatalf("snapshot = %#v, found %v, error %v", snapshot, found, err)
	}
	for name, damage := range map[string]func() error{
		"changed file": func() error {
			return os.WriteFile(filepath.Join(snapshot.Folder, "model.safetensors"), []byte("WEIGHTS"), 0o600)
		},
		"extra file": func() error { return os.WriteFile(filepath.Join(snapshot.Folder, "extra.txt"), []byte("x"), 0o600) },
	} {
		if err := damage(); err != nil {
			t.Fatal(err)
		}
		if _, found, err := manager.CompleteSnapshot(context.Background(), request); found || err != nil {
			t.Errorf("%s: reused %v, error %v", name, found, err)
		}
	}
}
