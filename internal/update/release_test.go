package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/hardware"
)

func TestDownloadRepositoryReleaseNormalizesVersionedArchiveRoot(t *testing.T) {
	cfg := testConfig(t)
	cfg.Backend.Mode = "llama_sdcpp"
	cfg.Updates.LlamaBinaryURL = ""
	cfg.Updates.LlamaRepositoryURL = "https://github.com/owner/repository"
	cfg.Updates.LlamaAssetGlob = "llama-*.tar.gz"
	cfg.Updates.SDCPPBinaryURL = "https://example.test/sdcpp"
	cfg.Updates.SDCPPSHA256 = sha256Hex("sdcpp")
	binRoot := filepath.Dir(filepath.Dir(cfg.Kobold.BinaryPath))
	cfg.Llama.BinaryPath = filepath.Join(binRoot, "llama", "llama-server")
	cfg.Llama.DataDir = filepath.Join(filepath.Dir(cfg.Kobold.DataDir), "llama")
	cfg.SDCPP.BinaryPath = filepath.Join(binRoot, "sdcpp", "sd-server")
	cfg.SDCPP.DataDir = filepath.Join(filepath.Dir(cfg.Kobold.DataDir), "sdcpp")
	archive := archivetest.TarGz(t, archivetest.Entry{Name: "llama-b999/llama-server", Content: "llama"}, archivetest.Entry{Name: "llama-b999/libllama.so", Content: "runtime"})
	digest := sha256.Sum256(archive)
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/repos/owner/repository/releases":
			_, _ = writer.Write([]byte(`[{"id": 1, "tag_name": "b999", "published_at": "` + time.Now().UTC().Format(time.RFC3339) + `", "assets": [{"name":"llama-b999.tar.gz","browser_download_url":"` + server.URL + `/llama-b999.tar.gz","digest":"sha256:` + hex.EncodeToString(digest[:]) + `"}]}]`))
		case "/llama-b999.tar.gz":
			_, _ = writer.Write(archive)
		case "/sdcpp":
			_, _ = writer.Write([]byte("sdcpp"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	manager := NewManager(cfg)
	manager.client = server.Client()
	manager.hardware = hardware.NewStatic(hardware.Info{GPUBackend: hardware.GPUBackendCPU})
	manager.prepareRepositoryRelease = func(_ context.Context, target downloadTarget, info hardware.Info) (backendrelease.ResolvedRelease, *backendrelease.StagedTrust, error) {
		manifest, err := json.Marshal(backendrelease.SignedManifest{
			Schema:     1,
			Repository: cfg.Updates.LlamaRepositoryURL,
			Releases: []backendrelease.SignedManifestRelease{{
				ID:          "1",
				Tag:         "b999",
				PublishedAt: time.Now().UTC(),
				Payloads: []backendrelease.SignedManifestPayload{{
					Name:   "llama-b999.tar.gz",
					URL:    server.URL + "/llama-b999.tar.gz",
					Length: int64(len(archive)),
					SHA256: hex.EncodeToString(digest[:]),
				}},
			}},
		})
		if err != nil {
			return backendrelease.ResolvedRelease{}, nil, err
		}
		release, err := releaseFromSignedManifest(manifest, target, backendrelease.NodeFromHardware(info), false)
		if err != nil {
			return backendrelease.ResolvedRelease{}, nil, err
		}
		trustRoot := filepath.Join(cfg.Llama.DataDir, "test-trust")
		stagingDir := filepath.Join(trustRoot, "staging")
		if err := os.MkdirAll(stagingDir, 0o700); err != nil {
			return backendrelease.ResolvedRelease{}, nil, err
		}
		return release, &backendrelease.StagedTrust{CurrentDir: filepath.Join(trustRoot, "current"), StagingDir: stagingDir}, nil
	}
	if err := manager.downloadRelease(context.Background(), manager.targets()[0]); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, cfg.Llama.BinaryPath, "llama")
	assertFileContent(t, filepath.Join(filepath.Dir(cfg.Llama.BinaryPath), "libllama.so"), "runtime")
	if manager.readMetadata(manager.targets()[0]).ReleaseTag != "b999" {
		t.Fatal("release metadata was not recorded")
	}
}
