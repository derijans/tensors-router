package backendrelease

import (
	"runtime"
	"strings"
	"testing"

	"tensors-router/internal/hardware"
)

func TestKnownAssetSelectionRequiresExactRuntimeWhenMultipleExist(t *testing.T) {
	platform := "linux"
	if runtime.GOOS == "windows" {
		platform = "win"
	}
	if runtime.GOOS == "darwin" {
		platform = "mac"
	}
	assets := []Asset{
		{Name: "llama-bin-" + platform + "-rocm-6.1-x64.tar.gz"},
		{Name: "llama-bin-" + platform + "-rocm-6.2-x64.tar.gz"},
	}
	payloads, err := selectReleasePayloads(ReleaseRequest{BackendID: "llama-server", Node: Node{OS: runtime.GOOS, Architecture: "amd64", Accelerator: hardware.GPUBackendROCm, ROCmVersion: "6.2"}}, assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(payloads) != 1 || payloads[0].Name != assets[1].Name {
		t.Fatalf("unexpected payloads %#v", payloads)
	}
	if _, err := selectReleasePayloads(ReleaseRequest{BackendID: "llama-server", Node: Node{OS: runtime.GOOS, Architecture: "amd64", Accelerator: hardware.GPUBackendROCm}}, assets); err == nil {
		t.Fatal("expected missing runtime version to reject ambiguous assets")
	}
}

func TestWhisperOfficialAssetSelectionMatchesPlatformArchitecture(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("official XCFramework assets do not contain whisper-server")
	}
	architecture := "x64"
	if runtime.GOARCH == "386" {
		architecture = "Win32"
	} else if runtime.GOARCH == "arm64" {
		architecture = "arm64"
	}
	name := "whisper-bin-" + architecture + ".zip"
	otherArchitecture := "arm64"
	if architecture == "arm64" {
		otherArchitecture = "x64"
	}
	if runtime.GOOS != "windows" {
		name = "whisper-bin-ubuntu-" + architecture + ".zip"
	}
	assets := []Asset{
		{Name: name},
		{Name: "whisper-bin-ubuntu-" + otherArchitecture + ".zip"},
		{Name: strings.TrimSuffix(name, ".zip") + "-blas.zip"},
		{Name: "whisper-model-large.bin"},
	}
	payloads, err := selectReleasePayloads(ReleaseRequest{BackendID: "whisper-server", Node: Node{OS: runtime.GOOS, Architecture: runtime.GOARCH, Accelerator: hardware.GPUBackendCPU}}, assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(payloads) != 1 || payloads[0].Name != name {
		t.Fatalf("unexpected whisper payloads %#v", payloads)
	}
}
