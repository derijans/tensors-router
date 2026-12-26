package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
	"tensors-router/internal/hardware"
)

type signedAsset struct {
	name    string
	content []byte
}

func installSignedRelease(t *testing.T, target downloadTarget, node backendrelease.Node, assets ...signedAsset) error {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		for _, asset := range assets {
			if request.URL.Path == "/"+asset.name {
				_, _ = writer.Write(asset.content)
				return
			}
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()
	release := backendrelease.SignedManifestRelease{ID: "1", Tag: "release", PublishedAt: time.Now().UTC()}
	for _, asset := range assets {
		release.Payloads = append(release.Payloads, backendrelease.SignedManifestPayload{Name: asset.name, URL: server.URL + "/" + asset.name, Length: int64(len(asset.content)), SHA256: sha256BytesHex(asset.content)})
	}
	manifest, err := json.Marshal(backendrelease.SignedManifest{Schema: 1, Repository: target.Source.RepositoryURL, Releases: []backendrelease.SignedManifestRelease{release}})
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(testConfig(t))
	manager.client = server.Client()
	manager.hardware = hardware.NewStatic(hardware.Info{})
	manager.prepareRepositoryRelease = func(context.Context, downloadTarget, hardware.Info) (backendrelease.ResolvedRelease, *backendrelease.StagedTrust, error) {
		resolved, err := releaseFromSignedManifest(manifest, target, node, false)
		if err != nil {
			return backendrelease.ResolvedRelease{}, nil, err
		}
		stagingDir := t.TempDir()
		return resolved, &backendrelease.StagedTrust{CurrentDir: filepath.Join(t.TempDir(), "current"), StagingDir: stagingDir}, nil
	}
	return manager.downloadRelease(context.Background(), target)
}

func officialTarget(t *testing.T, backendID string, binaryPath ...string) downloadTarget {
	t.Helper()
	kind, known := backendkind.Lookup(backendID)
	if !known {
		t.Fatalf("unknown backend %q", backendID)
	}
	root := t.TempDir()
	target := downloadTarget{Name: backendID, BinaryPath: filepath.Join(append([]string{root}, binaryPath...)...), DataDir: filepath.Join(root, "data"), MetadataName: "update.json"}
	target.Source.RepositoryURL = kind.OfficialRepositoryURL
	return target
}

func TestSignedKoboldProgramInstallsOnWindows(t *testing.T) {
	for _, accelerator := range []string{hardware.GPUBackendCUDA, hardware.GPUBackendVulkan, hardware.GPUBackendUnknown} {
		for _, assetGlob := range []string{"", "koboldcpp.exe"} {
			t.Run(accelerator+" glob "+assetGlob, func(t *testing.T) {
				target := officialTarget(t, backendkind.KoboldCPP, "kobold", "koboldcpp.exe")
				target.Source.AssetGlob = assetGlob
				node := backendrelease.Node{OS: "windows", Architecture: "amd64", Accelerator: accelerator, CUDAVersion: "13.1"}
				if err := installSignedRelease(t, target, node, signedAsset{"koboldcpp.exe", []byte("kobold")}); err != nil {
					t.Fatal(err)
				}
				assertFileContent(t, target.BinaryPath, "kobold")
			})
		}
	}
}

func TestLinuxCUDAReleaseInstallsLinkedAndRuntimeLibrariesNextToTheServer(t *testing.T) {
	target := officialTarget(t, backendkind.LlamaServer, "llama", "llama-server")
	node := backendrelease.Node{OS: "linux", Architecture: "amd64", Accelerator: hardware.GPUBackendCUDA, CUDAVersion: "13.6"}
	server := archivetest.TarGz(t,
		archivetest.Entry{Name: "llama-b13656/libllama.so", LinkTarget: "libllama.so.1"},
		archivetest.Entry{Name: "llama-b13656/libllama.so.1", LinkTarget: "libllama.so.1.2.0"},
		archivetest.Entry{Name: "llama-b13656/libllama.so.1.2.0", Content: "library"},
		archivetest.Entry{Name: "llama-b13656/llama-server", Content: "server"},
	)
	runtimeLibraries := archivetest.TarGz(t, archivetest.Entry{Name: "cudart-llama-b13656-bin-ubuntu-cuda-13.5-x64/libcudart.so.13", Content: "runtime"})
	err := installSignedRelease(t, target, node,
		signedAsset{"llama-b13656-bin-ubuntu-cuda-13.5-x64.tar.gz", server},
		signedAsset{"cudart-llama-b13656-bin-ubuntu-cuda-13.5-x64.tar.gz", runtimeLibraries},
	)
	if err != nil {
		t.Fatal(err)
	}
	installDir := filepath.Dir(target.BinaryPath)
	assertFileContent(t, target.BinaryPath, "server")
	assertFileContent(t, filepath.Join(installDir, "libllama.so"), "library")
	assertFileContent(t, filepath.Join(installDir, "libllama.so.1"), "library")
	assertFileContent(t, filepath.Join(installDir, "libcudart.so.13"), "runtime")
}

func TestSignedCPUBuildDoesNotReplaceAGPUBackend(t *testing.T) {
	target := officialTarget(t, backendkind.LlamaServer, "llama", "llama-server.exe")
	if err := os.MkdirAll(filepath.Dir(target.BinaryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target.BinaryPath, []byte("own CUDA build"), 0o755); err != nil {
		t.Fatal(err)
	}
	node := backendrelease.Node{OS: "windows", Architecture: "amd64", Accelerator: hardware.GPUBackendCUDA, CUDAVersion: "13.1"}
	err := installSignedRelease(t, target, node, signedAsset{"llama-b13656-bin-win-cpu-x64.zip", archivetest.Zip(t, archivetest.Entry{Name: "llama-server.exe", Content: "cpu"})})
	if err == nil || !strings.Contains(err.Error(), "no CUDA build") {
		t.Fatalf("got error %v, want a refusal that names the missing CUDA build", err)
	}
	assertFileContent(t, target.BinaryPath, "own CUDA build")
}

func TestArchiveWithAnUnsafeEntryKeepsTheInstalledBackend(t *testing.T) {
	target := officialTarget(t, backendkind.LlamaServer, "llama", "llama-server")
	if err := os.MkdirAll(filepath.Dir(target.BinaryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target.BinaryPath, []byte("incumbent"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := archivetest.TarGz(t, archivetest.Entry{Name: "llama-server", Content: "replacement"}, archivetest.Entry{Name: "NUL", Content: "device"})
	err := installSignedRelease(t, target, backendrelease.Node{OS: "linux", Architecture: "amd64"}, signedAsset{"llama-b13656-bin-ubuntu-x64.tar.gz", archive})
	if err == nil {
		t.Fatal("expected the archive to be refused")
	}
	assertFileContent(t, target.BinaryPath, "incumbent")
	if fileExists(filepath.Dir(target.BinaryPath) + ".staged") {
		t.Fatal("a refused archive left its staging directory behind")
	}
}
