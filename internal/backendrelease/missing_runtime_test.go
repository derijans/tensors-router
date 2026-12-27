package backendrelease

import (
	"strings"
	"testing"

	"tensors-router/internal/backendkind"
)

func TestABuildWithoutItsRuntimeArchiveCanBeInstalledWithAnExplanation(t *testing.T) {
	for _, test := range []struct {
		name      string
		backend   string
		node      Node
		file      string
		libraries string
		toolkit   string
	}{
		{"sd.cpp on windows", backendkind.SDServer, cudaNode("windows", "amd64", "13.5"), "sd-master-1-bin-win-cuda12-x64.zip", "cudart64_12.dll, cublas64_12.dll and cublasLt64_12.dll", "CUDA Toolkit 12,"},
		{"llama.cpp on linux", backendkind.LlamaServer, cudaNode("linux", "amd64", "13.5"), "llama-b1-bin-ubuntu-cuda-12.8-x64.tar.gz", "libcudart.so.12, libcublas.so.12 and libcublasLt.so.12", "CUDA Toolkit 12.8,"},
	} {
		t.Run(test.name, func(t *testing.T) {
			release := releaseOn(5, checkedAsset(test.file))
			filter := officialBuilds(test.backend, test.node)
			builds := filter.buildsIn(release)
			if len(builds) != 1 || builds[0].Problem != "" || builds[0].Recommended || builds[0].Missing == nil {
				t.Fatalf("builds = %+v", builds)
			}
			missing := builds[0].Missing
			steps := strings.Join(missing.Steps, "\n")
			if !strings.Contains(missing.Summary, test.libraries) || len(missing.Steps) != 3 || !strings.Contains(steps, test.toolkit) || !strings.Contains(steps, test.libraries) || !strings.Contains(steps, "Upload") {
				t.Fatalf("explanation = %+v", missing)
			}
			if _, err := filter.selectFrom(release, ConfirmedBuild{FileName: test.file}); err != nil {
				t.Fatalf("the install is refused: %v", err)
			}
		})
	}
}

func TestCompleteBuildsNeedNoExplanation(t *testing.T) {
	for _, test := range []struct {
		backend string
		release string
		node    Node
	}{
		{backendkind.SDServer, sdReleaseWithCUDA, cudaNode("linux", "amd64", "13.5")},
		{backendkind.SDServer, sdReleaseWithCUDA, cudaNode("windows", "amd64", "13.5")},
		{backendkind.LlamaServer, llamaRelease, cudaNode("linux", "amd64", "13.5")},
		{backendkind.WhisperServer, whisperRelease, cudaNode("windows", "amd64", "13.5")},
		{backendkind.WhisperServer, whisperRelease, cudaNode("windows", "arm64", "13.5")},
	} {
		release := Release{ID: "1"}
		for _, name := range realReleaseNames(t, test.release) {
			release.Assets = append(release.Assets, checkedAsset(name))
		}
		for _, build := range officialBuilds(test.backend, test.node).buildsIn(release) {
			if build.Missing != nil || build.Problem != "" {
				t.Errorf("%s: missing %+v, problem %q", build.Build.AssetName, build.Missing, build.Problem)
			}
		}
	}
}

func TestStepsAreGivenOnlyForAMissingGPURuntime(t *testing.T) {
	const (
		llamaLinux   = "llama-b1-bin-ubuntu-cuda-12.8-x64.tar.gz"
		llamaWindows = "llama-b1-bin-win-cuda-12.4-x64.zip"
	)
	for name, test := range map[string]struct {
		backend string
		files   []string
		library string
		want    string
	}{
		"cuda library named":               {backendkind.LlamaServer, []string{llamaLinux}, "libcublas.so.12", "CUDA Toolkit 12.8"},
		"cuda library of a complete build": {backendkind.SDServer, []string{"sd-master-1-bin-Linux-Ubuntu-24.04-x86_64-cuda12.zip"}, "libcudart.so.12", "CUDA Toolkit 12,"},
		"rocm library named":               {backendkind.SDServer, []string{"sd-master-1-bin-Linux-Ubuntu-24.04-x86_64-rocm-10.1.0.zip"}, "libamdhip64.so.7", "AMD ROCm 10.1.0"},
		"other library named":              {backendkind.LlamaServer, []string{llamaLinux}, "libgomp.so.1", ""},
		"windows without a name":           {backendkind.LlamaServer, []string{llamaWindows}, "", "CUDA Toolkit 12.4"},
		"windows with the runtime archive": {backendkind.LlamaServer, []string{llamaWindows, "cudart-llama-bin-win-cuda-12.4-x64.zip"}, "", ""},
		"windows build with own libraries": {backendkind.WhisperServer, []string{"whisper-bin-win-cuda-12.4.0-x64.zip"}, "", ""},
		"build without a gpu":              {backendkind.LlamaServer, []string{"llama-b1-bin-ubuntu-x64.tar.gz"}, "libcudart.so.12", ""},
		"file with an unknown name":        {backendkind.LlamaServer, []string{"my-build.zip"}, "libcudart.so.12", ""},
	} {
		steps := strings.Join(StepsForMissingLibrary(test.backend, test.files, test.library), "\n")
		if test.want == "" && steps != "" || !strings.Contains(steps, test.want) {
			t.Errorf("%s: steps = %q, want %q", name, steps, test.want)
		}
	}
}

func TestEveryProblemSaysWhatToDo(t *testing.T) {
	unfinished, unchecked := checkedAsset(llamaCPU), checkedAsset(llamaVulkan)
	unfinished.Size, unchecked.SHA256 = 0, ""
	builds := officialBuilds(backendkind.LlamaServer, cpuNode("windows", "amd64")).buildsIn(releaseOn(5, unfinished, unchecked))
	if len(builds) != 2 || !strings.Contains(builds[0].Problem, "check again later") || !strings.Contains(builds[1].Problem, "direct link") {
		t.Fatalf("builds = %+v", builds)
	}
}
