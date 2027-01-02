package vllmconversion

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tensors-router/internal/vllm"
)

const validDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func existingFileTarget() Target {
	return Target{
		Snapshot:     vllm.SnapshotIdentity{Repository: "Qwen/Qwen3-8B", Revision: "abc", Path: "/data/model-files/set", TreeDigest: validDigest},
		GGUF:         &vllm.GGUFWeights{Path: "/models/qwen.gguf", SHA256: validDigest},
		ContextLimit: 40960, LayerCount: 36, HasGenerationConfig: true,
	}
}

func downloadTarget() Target {
	return Target{Snapshot: vllm.SnapshotIdentity{Repository: "Qwen/Qwen3-8B-AWQ", Revision: "abc", Path: "/models/snapshot", TreeDigest: validDigest}, ContextLimit: 40960}
}

func converted(t *testing.T, config string, target Target) (Result, vllm.VLLMModelConfig) {
	t.Helper()
	source, err := ParseSource([]byte(config), "kobold")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Convert(source, target)
	if err != nil {
		t.Fatal(err)
	}
	content, err := json.Marshal(result.Config)
	if err != nil {
		t.Fatal(err)
	}
	model, err := vllm.ParseModelConfig(content)
	if err != nil {
		t.Fatalf("the new config is not valid: %v\n%s", err, content)
	}
	return result, model
}

func TestConvertedConfigStartsVLLMWithTheOldModelFile(t *testing.T) {
	_, model := converted(t, `{"backend_mode":"llama_sdcpp","model_param":"/models/qwen.gguf","contextsize":16384,"gendefaults":"{\"temperature\":0.7,\"rep_pen\":1.05}","sdmodel":"/models/image.safetensors","whispermodel":"/models/voice.bin"}`, existingFileTarget())

	arguments, err := vllm.BuildServeArguments(model, "/private/vllm.sock")
	if err != nil {
		t.Fatal(err)
	}
	launched := strings.Join(arguments, " ")
	for _, expected := range []string{
		"serve /models/qwen.gguf ", "--tokenizer /data/model-files/set ", "--runner generate", "--max-model-len 16384",
		`--override-generation-config {"repetition_penalty":1.05,"temperature":0.7}`,
	} {
		if !strings.Contains(launched, expected) {
			t.Errorf("%q is missing in %s", expected, launched)
		}
	}
}

func TestConvertedConfigAfterADownloadNamesOnlyTheDownloadedModel(t *testing.T) {
	result, model := converted(t, `{"model_param":"/models/llama.gguf","contextsize":8192}`, downloadTarget())

	if model.GGUF != nil || model.Snapshot.Repository != "Qwen/Qwen3-8B-AWQ" || model.AllowIncompatibleModel {
		t.Fatalf("model = %#v", model)
	}
	for field := range result.Config {
		if !slices.Contains([]string{"backend_mode", "vllm"}, field) {
			t.Errorf("unexpected field %q in the new config", field)
		}
	}
}

func TestContextIsLoweredToTheLimitOfTheModelAndReported(t *testing.T) {
	result, model := converted(t, `{"model_param":"/models/qwen.gguf","contextsize":131072}`, existingFileTarget())

	line, _ := result.Report.Field("contextsize")
	if model.Settings.MaxModelLength != 40960 || line.Group != GroupChanged || line.Old != "131072" || line.New != "40960" {
		t.Fatalf("length = %d, line = %#v", model.Settings.MaxModelLength, line)
	}
}

func TestRouterFieldsAreKeptAsTheyAre(t *testing.T) {
	result, _ := converted(t, `{"model_param":"/models/qwen.gguf","jinja_kwargs":{"enable_thinking":false},"router_jinja_kwargs_precedence":"client","router_idle_unload_seconds":600,"router_unload_policy":["text"]}`, existingFileTarget())

	for field, want := range map[string]string{
		"jinja_kwargs": `{"enable_thinking":false}`, "router_jinja_kwargs_precedence": `"client"`, "router_idle_unload_seconds": "600", "router_unload_policy": `["text"]`,
	} {
		line, _ := result.Report.Field(field)
		if string(result.Config[field]) != want || line.Group != GroupKept {
			t.Errorf("%s = %s, line %#v", field, result.Config[field], line)
		}
	}
}

func TestUnsupportedSamplersAreListedOneByOne(t *testing.T) {
	result, model := converted(t, `{"model_param":"/models/qwen.gguf","gendefaults":{"top_k":40,"typical":0.9,"xtc_probability":0.5}}`, existingFileTarget())

	if arguments := strings.Join(model.ServeArgs, " "); arguments != `--override-generation-config {"top_k":40}` {
		t.Fatalf("serve_args = %q", arguments)
	}
	for _, field := range []string{"gendefaults.typical_p", "gendefaults.xtc_probability"} {
		if line, found := result.Report.Field(field); !found || line.Group != GroupLost {
			t.Errorf("%s = %#v", field, line)
		}
	}
}

func TestLossesThatChangeAnswersNeedAConfirmation(t *testing.T) {
	result, _ := converted(t, `{"model_param":"/models/qwen.gguf","lora":["/models/style.gguf"],"mmproj":"/models/mmproj.gguf","ropeconfig":[0,1],"jinjatemplate":"/t.jinja","draftmodel":"/models/draft.gguf"}`, existingFileTarget())

	if missing := result.Report.UnconfirmedLosses(nil); !slices.Equal(slices.Sorted(slices.Values(missing)), []string{"jinjatemplate", "lora", "mmproj", "ropeconfig"}) {
		t.Fatalf("losses to confirm = %v", missing)
	}
	if missing := result.Report.UnconfirmedLosses([]string{"lora", "mmproj", "ropeconfig", "jinjatemplate"}); len(missing) != 0 {
		t.Fatalf("still unconfirmed: %v", missing)
	}
}

const configSavedByKoboldCpp = `{"model":[],"model_param":"/models/gemma.gguf","port":5001,"port_param":5001,"host":"","threads":11,"usecuda":null,
"usecpu":false,"contextsize":8192,"gpulayers":-1,"tensor_split":null,"maingpu":-1,"batchsize":512,"blasthreads":null,"splitmode":"layer",
"lora":null,"loramult":1.0,"noshift":false,"ropeconfig":[0.0,10000.0],"overridenativecontext":0,"multiuser":10,"quiet":true,"mmproj":null,
"visionmaxres":1024,"visionmintokens":-1,"visionmaxtokens":-1,"draftmodel":null,"draftamount":8,"draftgpulayers":999,"draftgpusplit":null,
"password":null,"chatcompletionsadapter":"AutoGuess","jinja":false,"jinjatemplate":"","quantkv":"f16","moeexperts":-1,"moecpu":0,
"defaultgenamt":1024,"maxrequestsize":32,"overridekv":null,"singleinstance":false,"mcpfile":null,"autofitpadding":1024,"hordekey":"",
"sdmodel":"","sdthreads":11,"sdconvdirect":"off","sdloramult":[1.0],"sdtiledvae":768,"sdmaingpu":-1,"ttsmodel":"","ttsmaxlen":4096,
"ttsthreads":11,"embeddingsmodel":"","admin":false,"admindir":"/configs","reqtimeout":600,"istemplate":false}`

func TestDefaultsSavedByKoboldCppAreNoLosses(t *testing.T) {
	result, _ := converted(t, configSavedByKoboldCpp, existingFileTarget())

	var lost []string
	for _, line := range result.Report {
		if line.Group == GroupLost {
			lost = append(lost, line.Field)
		}
	}
	if !slices.Equal(lost, []string{"tool_calls", "koboldcpp_api"}) {
		t.Fatalf("lost = %v", lost)
	}
}

func TestOptionsOfAUsedFeatureAreLosses(t *testing.T) {
	result, _ := converted(t, `{"model_param":"/models/qwen.gguf","lora":["/models/style.gguf"],"loramult":0.5,"quantkv":"q8_0","chatcompletionsadapter":"Alpaca","draftmodel":"/d.gguf","draftamount":8,"sdmodel":"/sd.gguf","sdthreads":4}`, existingFileTarget())

	for _, field := range []string{"loramult", "quantkv", "chatcompletionsadapter", "draftamount", "sdthreads"} {
		if line, _ := result.Report.Field(field); line.Group != GroupLost {
			t.Errorf("%s = %#v", field, line)
		}
	}
}

func TestImagesWorkOnlyWithADownloadedModelThatSeesThem(t *testing.T) {
	config := `{"model_param":"/models/gemma.gguf","mmproj":"/models/mmproj.gguf"}`
	sees := downloadTarget()
	sees.SeesImages = true
	for name, test := range map[string]struct {
		target Target
		task   string
		group  Group
	}{
		"existing file":       {existingFileTarget(), "generate", GroupLost},
		"download that sees":  {sees, "multimodal", GroupChanged},
		"download that can't": {downloadTarget(), "generate", GroupLost},
	} {
		result, model := converted(t, config, test.target)
		if line, _ := result.Report.Field("mmproj"); model.Task != test.task || line.Group != test.group {
			t.Errorf("%s: task %q, line %#v", name, model.Task, line)
		}
	}
}

func TestPartialGPUOffloadIsAWarningButFullOffloadIsNot(t *testing.T) {
	for layers, want := range map[string]Group{"20": GroupLost, "36": GroupUnneeded, "999": GroupUnneeded, "-1": GroupUnneeded} {
		result, _ := converted(t, `{"model_param":"/models/qwen.gguf","gpulayers":`+layers+`}`, existingFileTarget())
		if line, _ := result.Report.Field("gpulayers"); line.Group != want {
			t.Errorf("%s layers: %#v, want %s", layers, line, want)
		}
	}
}

func TestMemoryIsExplainedForTheDeviceOfTheNode(t *testing.T) {
	onCPU := existingFileTarget()
	onCPU.RunsOnCPU = true
	for want, target := range map[string]Target{"system memory": onCPU, "whole GPU": existingFileTarget()} {
		result, _ := converted(t, `{"model_param":"/models/qwen.gguf"}`, target)
		if line, _ := result.Report.Field("memory"); !strings.Contains(line.Note, want) {
			t.Errorf("note = %q, want it to name the %s", line.Note, want)
		}
	}
}

func TestPrefixedLlamaFieldsAreReadLikePlainOnes(t *testing.T) {
	_, model := converted(t, `{"backend_mode":"llama_sdcpp","llama_model_param":"/models/qwen.gguf","llama_contextsize":4096}`, existingFileTarget())
	if model.Settings.MaxModelLength != 4096 {
		t.Fatalf("length = %d", model.Settings.MaxModelLength)
	}
}

func TestDownloadedSnapshotCompletesThePreparedConfig(t *testing.T) {
	target := downloadTarget()
	target.Snapshot.Path, target.Snapshot.TreeDigest = "", ""
	target.MemoryShare = 0.4
	source, err := ParseSource([]byte(`{"model_param":"/models/a.gguf","contextsize":2048}`), "kobold")
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := Convert(source, target)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.ToSlash("/storage/.snapshots/Qwen/Qwen3-8B-AWQ/abc")

	completed, err := WithDownloadedSnapshot(prepared.Config, vllm.SnapshotIdentity{Repository: "Qwen/Qwen3-8B-AWQ", Revision: "abc", Path: folder, TreeDigest: validDigest})
	if err != nil {
		t.Fatal(err)
	}

	content, _ := json.Marshal(completed)
	model, err := vllm.ParseModelConfig(content)
	if err != nil || model.Snapshot.Path != folder || model.Settings.MaxModelLength != 2048 || model.Settings.GPUUtilization != 0.4 {
		t.Fatalf("model = %#v, error = %v", model, err)
	}
	if strings.Contains(string(prepared.Config["vllm"]), folder) {
		t.Fatal("the prepared config was changed")
	}
}
