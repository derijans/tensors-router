package vllm

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type ggufModelFiles struct {
	snapshot string
	weights  string
	digest   string
}

func ggufHeader(architecture string) []byte {
	var header bytes.Buffer
	writeText := func(text string) {
		_ = binary.Write(&header, binary.LittleEndian, uint64(len(text)))
		header.WriteString(text)
	}
	const version, tensorCount, keyCount, stringType = uint32(3), uint64(0), uint64(1), uint32(8)
	header.WriteString("GGUF")
	_ = binary.Write(&header, binary.LittleEndian, version)
	_ = binary.Write(&header, binary.LittleEndian, tensorCount)
	_ = binary.Write(&header, binary.LittleEndian, keyCount)
	writeText("general.architecture")
	_ = binary.Write(&header, binary.LittleEndian, stringType)
	writeText(architecture)
	return header.Bytes()
}

func writeGGUFModel(t *testing.T, architecture string, modelConfig string) ggufModelFiles {
	t.Helper()
	content := ggufHeader(architecture)
	files := ggufModelFiles{snapshot: writeSnapshotFiles(t, "tokenizer.json"), weights: filepath.Join(t.TempDir(), "tiny-Q4_K_M.gguf"), digest: sha256Hex(content)}
	for path, fileContent := range map[string][]byte{files.weights: content, filepath.Join(files.snapshot, "config.json"): []byte(modelConfig)} {
		if err := os.WriteFile(path, fileContent, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func (files ggufModelFiles) config(extraFields string) string {
	gguf := `,"gguf":{"path":"` + filepath.ToSlash(files.weights) + `","sha256":"` + files.digest + `"}`
	return snapshotModelConfig(files.snapshot, gguf+extraFields)
}

func TestGGUFModelStartsWithItsOwnConfigAndTokenizer(t *testing.T) {
	files := writeGGUFModel(t, "qwen3", `{"model_type":"qwen3"}`)
	path := writeModelConfig(t, files.config(`,"runner":"generate"`))
	if err := CheckModelConfig(path, ModelPolicy{}); err != nil {
		t.Fatal(err)
	}
	configuration, err := LoadModelConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	active := activeEnvironment{Path: "/environment", ProfileID: PackageProfileCUDA, InstallMethod: installMethodPackages, GGUFPlugin: ggufPluginState{Version: ggufPluginVersion}}

	_, arguments, environment, err := runtimeLaunchCommand(active, configuration, "/private/vllm.sock", false, DefaultLaunchOptions(), false)
	if err != nil {
		t.Fatal(err)
	}

	if launched := strings.Join(arguments, " "); !strings.Contains(launched, "serve "+files.weights+" ") || !strings.Contains(launched, "--tokenizer "+files.snapshot+" ") {
		t.Errorf("the GGUF file and its own folder are not both named: %s", launched)
	}
	for _, variable := range []string{"VLLM_PLUGINS=gguf", "VLLM_RELOAD_MODE=layerwise", "HF_HUB_OFFLINE=1"} {
		if !slices.Contains(environment, variable) {
			t.Errorf("%s is missing in %v", variable, environment)
		}
	}
}

func TestGGUFPluginStaysOffForOrdinaryModels(t *testing.T) {
	ordinary := VLLMModelConfig{Snapshot: SnapshotIdentity{Path: "/models/snapshot", TreeDigest: strings.Repeat("a", 64)}}
	for _, test := range []struct {
		name     string
		active   activeEnvironment
		expected []string
	}{
		{"install with the plugin", activeEnvironment{InstallMethod: installMethodPackages, GGUFPlugin: ggufPluginState{Version: ggufPluginVersion}}, []string{"VLLM_PLUGINS="}},
		{"install where the plugin is broken", activeEnvironment{InstallMethod: installMethodPackages, GGUFPlugin: ggufPluginState{Error: "register the GGUF plugin: exit status 1"}}, []string{"VLLM_PLUGINS="}},
		{"install without the plugin", activeEnvironment{InstallMethod: installMethodPackages}, nil},
		{"signed profile with plugins of its own", activeEnvironment{InstallMethod: "wheel"}, nil},
	} {
		_, _, environment, err := runtimeLaunchCommand(test.active, ordinary, "/private/vllm.sock", false, DefaultLaunchOptions(), false)
		if err != nil {
			t.Fatal(err)
		}
		pluginVariables := slices.DeleteFunc(environment, func(variable string) bool {
			return !strings.HasPrefix(variable, "VLLM_PLUGINS") && !strings.HasPrefix(variable, "VLLM_RELOAD_MODE")
		})
		if !slices.Equal(pluginVariables, test.expected) {
			t.Errorf("%s starts with %v, want %v", test.name, pluginVariables, test.expected)
		}
	}
}

func TestGGUFConfigsThatCannotWorkAreRefused(t *testing.T) {
	qwen := writeGGUFModel(t, "qwen3", `{"model_type":"qwen3"}`)
	withoutTokenizer := writeGGUFModel(t, "qwen3", `{"model_type":"qwen3"}`)
	if err := os.Remove(filepath.Join(withoutTokenizer.snapshot, "tokenizer.json")); err != nil {
		t.Fatal(err)
	}
	withoutConfig := writeGGUFModel(t, "qwen3", `{}`)
	if err := os.Remove(filepath.Join(withoutConfig.snapshot, "config.json")); err != nil {
		t.Fatal(err)
	}
	missingWeights := ggufModelFiles{snapshot: qwen.snapshot, weights: filepath.Join(t.TempDir(), "gone.gguf"), digest: qwen.digest}
	for _, test := range []struct {
		name    string
		content string
		want    string
	}{
		{"Mistral file that calls itself llama", writeGGUFModel(t, "llama", `{"model_type":"mistral3"}`).config(""), "wrong order"},
		{"Mistral inside a larger model", writeGGUFModel(t, "mistral3", `{"model_type":"mistral3","text_config":{"model_type":"mistral"}}`).config(""), "wrong order"},
		{"no tokenizer", withoutTokenizer.config(""), "needs the tokenizer"},
		{"no config.json", withoutConfig.config(""), "needs config.json"},
		{"GGUF file is gone", missingWeights.config(""), "vllm.gguf.path"},
		{"pooling model", qwen.config(`,"runner":"pooling"`), "text generation only"},
		{"images", qwen.config(`,"task":"multimodal"`), "text generation only"},
		{"LoRA", qwen.config(`,"static_adapters":[{"name":"style","path":"/models/style","tree_digest":"` + strings.Repeat("b", 64) + `"}]`), "static_adapters"},
		{"split file", strings.ReplaceAll(qwen.config(""), "tiny-Q4_K_M.gguf", "tiny-00001-of-00002.gguf"), "merge the parts"},
		{"not a GGUF file", strings.ReplaceAll(qwen.config(""), "tiny-Q4_K_M.gguf", "model.safetensors"), "path of a .gguf file"},
		{"no checksum", strings.ReplaceAll(qwen.config(""), qwen.digest, ""), "sha256"},
		{"a tokenizer of the user's choice", qwen.config(`,"serve_args":["--tokenizer=other/model"]`), "router-owned"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := CheckModelConfig(writeModelConfig(t, test.content), ModelPolicy{}); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected a refusal naming %q, got %v", test.want, err)
			}
		})
	}
}

func TestEmptiedGGUFSectionCountsAsAbsent(t *testing.T) {
	configuration, err := ParseModelConfig([]byte(snapshotModelConfig("/models/snapshot", `,"gguf":{}`)))
	if err != nil || configuration.GGUF != nil {
		t.Fatalf("an emptied section still asks for a GGUF file: %+v, %v", configuration.GGUF, err)
	}
}

func TestChangedGGUFFileIsNotLoaded(t *testing.T) {
	files := writeGGUFModel(t, "qwen3", `{"model_type":"qwen3"}`)
	weights := GGUFWeights{Path: files.weights, SHA256: files.digest}
	if err := weights.verify(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files.weights, []byte("{x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := weights.verify(); err == nil || !strings.Contains(err.Error(), "does not match vllm.gguf.sha256") {
		t.Fatalf("a changed GGUF file was accepted: %v", err)
	}
}

func TestIncompatibleModelCanBeTriedOnlyOnRequest(t *testing.T) {
	const override = `,"allow_incompatible_model":true`
	llama := writeGGUFModel(t, "llama", `{"model_type":"llama"}`)
	if err := CheckModelConfig(writeModelConfig(t, llama.config("")), ModelPolicy{}); err == nil || !strings.Contains(err.Error(), "incompatible model") || !strings.Contains(err.Error(), "allow_incompatible_model") {
		t.Fatalf("the refusal does not name the way to try it anyway: %v", err)
	}
	if err := CheckModelConfig(writeModelConfig(t, llama.config(override)), ModelPolicy{}); err != nil {
		t.Fatalf("the override is ignored: %v", err)
	}

	withoutTokenizer := writeGGUFModel(t, "llama", `{"model_type":"llama"}`)
	if err := os.Remove(filepath.Join(withoutTokenizer.snapshot, "tokenizer.json")); err != nil {
		t.Fatal(err)
	}
	notGGUF := writeGGUFModel(t, "llama", `{"model_type":"llama"}`)
	if err := os.WriteFile(notGGUF.weights, []byte("plain text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"missing tokenizer":      withoutTokenizer.config(override),
		"not a GGUF file":        notGGUF.config(override),
		"remote code":            llama.config(override + `,"trust_remote_code":true`),
		"rejected serve option":  llama.config(override + `,"serve_args":["--tokenizer=other/model"]`),
		"no checksum":            strings.ReplaceAll(llama.config(override), llama.digest, ""),
		"split file":             strings.ReplaceAll(llama.config(override), "tiny-Q4_K_M.gguf", "tiny-00001-of-00002.gguf"),
		"section without a GGUF": `{"backend_mode":"vllm","model_param":"/models/tiny.gguf","allow_incompatible_model":true}`,
	} {
		if err := CheckModelConfig(writeModelConfig(t, content), ModelPolicy{}); err == nil {
			t.Errorf("the override also skips: %s", name)
		}
	}
}

type installedVLLM struct {
	Service
	state     State
	loadError error
}

func (service installedVLLM) State(context.Context) State { return service.state }

func (service installedVLLM) Load(context.Context, RuntimeLoadRequest) (RuntimeStatus, error) {
	return RuntimeStatus{}, service.loadError
}

func (service installedVLLM) Runtime(context.Context, RuntimeKind) (RuntimeStatus, error) {
	return RuntimeStatus{}, nil
}

func TestGGUFConfigIsRefusedWhenTheInstalledVLLMCannotReadIt(t *testing.T) {
	path := writeModelConfig(t, writeGGUFModel(t, "llama", `{"model_type":"llama"}`).config(`,"allow_incompatible_model":true`))
	for _, test := range []struct {
		name  string
		state State
		want  string
	}{
		{"CPU install, or CUDA install of an older router", State{LifecycleState: LifecycleReady}, "Change installation"},
		{"CUDA install where the plugin failed", State{LifecycleState: LifecycleReady, GGUFPluginError: "no matching distribution"}, "no matching distribution"},
		{"CUDA install with the plugin", State{LifecycleState: LifecycleReady, GGUFPluginVersion: ggufPluginVersion}, ""},
		{"nothing installed is reported by the load itself", State{LifecycleState: LifecycleNeedsInit}, ""},
	} {
		err := NewBackend(installedVLLM{state: test.state}, RuntimeGeneration, "", ModelPolicy{}).CheckModelConfig(path)
		if test.want == "" && err != nil || test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "chat.kcpps")) {
			t.Errorf("%s: %v", test.name, err)
		}
	}
}

func TestFailedLoadSaysThatTheOverrideWasUsed(t *testing.T) {
	failing := installedVLLM{loadError: errors.New("unknown tensor")}
	compatible := writeModelConfig(t, writeGGUFModel(t, "qwen3", `{"model_type":"qwen3"}`).config(`,"allow_incompatible_model":true`))
	incompatible := writeModelConfig(t, writeGGUFModel(t, "llama", `{"model_type":"llama"}`).config(`,"allow_incompatible_model":true`))

	if err := NewBackend(failing, RuntimeGeneration, "", ModelPolicy{}).ReloadConfig(context.Background(), incompatible); !errors.Is(err, failing.loadError) || !strings.Contains(err.Error(), "allow_incompatible_model was used") || !strings.Contains(err.Error(), "answers may be wrong") {
		t.Errorf("the load error hides the override: %v", err)
	}
	if err := NewBackend(failing, RuntimeGeneration, "", ModelPolicy{}).ReloadConfig(context.Background(), compatible); err == nil || err.Error() != "unknown tensor" {
		t.Errorf("a compatible model is blamed on the override: %v", err)
	}
}
