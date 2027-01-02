package vllmconvert

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

func smallQwenFiles(marker string) map[string]string {
	return map[string]string{"config.json": smallQwenConfig, "tokenizer.json": `{"marker":"` + marker + `"}`, "tokenizer_config.json": `{"chat_template":"x"}`}
}

func (harness *harness) applyExisting(config string, draftID string, change func(*siteapi.VLLMConversionRequest)) answer {
	harness.t.Helper()
	preview := harness.preview(siteapi.VLLMConversionRequest{Config: config, DraftID: draftID})
	request := siteapi.VLLMConversionRequest{Config: config, DraftID: draftID, ConfigSHA256: preview.ConfigSHA256, Name: preview.Name}
	if change != nil {
		change(&request)
	}
	return harness.post("/apply", request, nil)
}

func (harness *harness) model(id string) vllm.VLLMModelConfig {
	harness.t.Helper()
	model, err := vllm.ParseModelConfig([]byte(harness.readConfig(id)))
	if err != nil {
		harness.t.Fatalf("%s: %v", id, err)
	}
	return model
}

func TestTwoModelsInOneFolderAreConvertedWithTheirOwnFiles(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	first := harness.configFor(ggufFile(t, harness.models, "first-Q4.gguf", "qwen3", 2), `,"contextsize":2048`)
	harness.writeConfig("first", first)
	harness.writeConfig("second", harness.configFor(ggufFile(t, harness.models, "second-Q4.gguf", "qwen3", 2), ``))

	for _, config := range []string{"first", "second"} {
		if received := harness.applyExisting(config, harness.uploadedDraft(smallQwenFiles(config)), nil); received.status != http.StatusOK {
			t.Fatalf("%s: %d %s", config, received.status, received.body)
		}
	}

	converted := map[string]vllm.VLLMModelConfig{"first": harness.model("first-vllm"), "second": harness.model("second-vllm")}
	if converted["first"].Snapshot.Path == converted["second"].Snapshot.Path {
		t.Fatal("both models use the same config and tokenizer folder")
	}
	for name, model := range converted {
		if filepath.Base(model.GGUF.Path) != name+"-Q4.gguf" {
			t.Errorf("%s uses %s", name, model.GGUF.Path)
		}
		if err := vllm.VerifySnapshot(model.Snapshot); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if tokenizer, err := os.ReadFile(filepath.Join(model.Snapshot.Path, "tokenizer.json")); err != nil || !strings.Contains(string(tokenizer), name) {
			t.Errorf("%s has the tokenizer %s, error %v", name, tokenizer, err)
		}
	}
	if harness.readConfig("first") != first {
		t.Fatal("the old config was changed")
	}
	if files, _ := os.ReadDir(harness.models); len(files) != 2 {
		t.Fatalf("something was written next to the models: %v", files)
	}
}

func TestOverrideAllowsIncompatibleModelsButNotBlockedOnes(t *testing.T) {
	for name, test := range map[string]struct {
		service   *fakeVLLM
		file      string
		arch      string
		layers    uint32
		code      string
		override  bool
		writeFlag bool
	}{
		"Llama file":         {vllmFor("cuda", "0.0.5"), "a.gguf", "llama", 2, "gguf_weights_misread", true, true},
		"vLLM for CPU":       {vllmFor("cpu", ""), "a.gguf", "qwen3", 2, "needs_nvidia", true, false},
		"no plugin":          {vllmFor("cuda", ""), "a.gguf", "qwen3", 2, "no_gguf_support", true, false},
		"files do not match": {vllmFor("cuda", "0.0.5"), "a.gguf", "qwen3", 40, "model_files_mismatch", true, false},
		"split into parts":   {vllmFor("cuda", "0.0.5"), "a-00001-of-00002.gguf", "qwen3", 2, "split_gguf", false, false},
		"compatible":         {vllmFor("cuda", "0.0.5"), "a.gguf", "qwen3", 2, "", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			harness := newHarness(t, test.service)
			harness.writeConfig("old", harness.configFor(ggufFile(t, harness.models, test.file, test.arch, test.layers), ""))
			draftID := harness.uploadedDraft(smallQwenFiles("x"))
			preview := harness.preview(siteapi.VLLMConversionRequest{Config: "old", DraftID: draftID})
			reported := ""
			for _, problem := range append(preview.Incompatible, preview.Blockers...) {
				reported = problem.Code
			}
			if reported != test.code {
				t.Fatalf("reported %q, want %q", reported, test.code)
			}

			refused := harness.applyExisting("old", draftID, nil)
			if (refused.status == http.StatusOK) != (test.code == "") {
				t.Fatalf("without the override: %d %s", refused.status, refused.body)
			}
			if test.code == "" {
				if harness.model("old-vllm").AllowIncompatibleModel {
					t.Fatal("a compatible model got the override")
				}
				return
			}
			if harness.readConfig("old-vllm") != "" {
				t.Fatal("a refused conversion wrote a config")
			}
			allowed := harness.applyExisting("old", draftID, func(request *siteapi.VLLMConversionRequest) { request.AllowIncompatible = true })
			if (allowed.status == http.StatusOK) != test.override {
				t.Fatalf("with the override: %d %s", allowed.status, allowed.body)
			}
			if test.override && harness.model("old-vllm").AllowIncompatibleModel != test.writeFlag {
				t.Fatalf("allow_incompatible_model is %v, want %v", !test.writeFlag, test.writeFlag)
			}
		})
	}
}

func TestConversionNeedsConfirmedLossesAndAnUnchangedConfig(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	old := harness.configFor(ggufFile(t, harness.models, "a.gguf", "qwen3", 2), `,"lora":["/models/style.gguf"]`)
	harness.writeConfig("old", old)
	draftID := harness.uploadedDraft(smallQwenFiles("x"))

	if received := harness.applyExisting("old", draftID, nil); received.status != http.StatusBadRequest || received.code != "unconfirmed_losses" {
		t.Fatalf("unconfirmed loss: %d %s", received.status, received.body)
	}
	confirm := func(request *siteapi.VLLMConversionRequest) { request.ConfirmedLosses = []string{"lora"} }
	changed := harness.applyExisting("old", draftID, func(request *siteapi.VLLMConversionRequest) {
		confirm(request)
		harness.writeConfig("old", strings.Replace(old, "style", "other", 1))
	})
	if changed.status != http.StatusConflict || changed.code != "config_changed" {
		t.Fatalf("changed config: %d %s", changed.status, changed.body)
	}
	if received := harness.applyExisting("old", draftID, confirm); received.status != http.StatusOK {
		t.Fatalf("confirmed: %d %s", received.status, received.body)
	}
}

func TestTwoConversionsWithOneNameLeaveOneCompleteConfig(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	harness.writeConfig("old", harness.configFor(ggufFile(t, harness.models, "a.gguf", "qwen3", 2), ""))
	drafts := []string{harness.uploadedDraft(smallQwenFiles("one")), harness.uploadedDraft(smallQwenFiles("two"))}
	digest := harness.preview(siteapi.VLLMConversionRequest{Config: "old"}).ConfigSHA256
	var conversions sync.WaitGroup
	statuses := make([]int, len(drafts))
	for index, draftID := range drafts {
		conversions.Add(1)
		go func() {
			defer conversions.Done()
			statuses[index] = harness.post("/apply", siteapi.VLLMConversionRequest{Config: "old", DraftID: draftID, ConfigSHA256: digest, Name: "same"}, nil).status
		}()
	}
	conversions.Wait()

	succeeded := 0
	for _, status := range statuses {
		if status == http.StatusOK {
			succeeded++
		}
	}
	if succeeded != 1 {
		t.Fatalf("statuses = %v, want exactly one success", statuses)
	}
	if err := vllm.VerifySnapshot(harness.model("same").Snapshot); err != nil {
		t.Fatal(err)
	}
}

func TestNamesAreComparedWithoutCase(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	harness.writeConfig("Model", harness.configFor(ggufFile(t, harness.models, "a.gguf", "qwen3", 2), ""))
	harness.writeConfig("model-VLLM", `{"model_param":"/x.gguf"}`)

	if name := harness.preview(siteapi.VLLMConversionRequest{Config: "Model"}).Name; name != "Model-vllm-2" {
		t.Fatalf("suggested name = %q", name)
	}
	preview := harness.preview(siteapi.VLLMConversionRequest{Config: "Model", Name: "MODEL"})
	if len(preview.Blockers) != 1 || preview.Blockers[0].Code != "name_taken" {
		t.Fatalf("blockers = %#v", preview.Blockers)
	}
}

func TestUploadRefusesOtherFilesAndUnknownDrafts(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	draftID := harness.uploadedDraft(nil)
	for name, want := range map[string]int{"modeling.py": http.StatusBadRequest, "../config.json": http.StatusBadRequest, "model.safetensors": http.StatusBadRequest, "config.json": http.StatusOK} {
		if received := harness.upload(draftID, name, "{}"); received.status != want {
			t.Errorf("%s: %d %s", name, received.status, received.body)
		}
	}
	if received := harness.upload(strings.Repeat("0", 32), "config.json", "{}"); received.status != http.StatusNotFound {
		t.Errorf("unknown draft: %d %s", received.status, received.body)
	}
}

func TestConfigAndTokenizerCanComeFromTheRepository(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	harness.deps.origin = "someone/Qwen3-GGUF"
	harness.writeConfig("old", harness.configFor(ggufFile(t, harness.models, "a.gguf", "qwen3", 2), ""))
	if originals := harness.preview(siteapi.VLLMConversionRequest{Config: "old"}).Originals; len(originals) != 1 || originals[0] != "Qwen/Qwen3-8B" {
		t.Fatalf("suggested %v", originals)
	}
	var draft siteapi.VLLMConversionDraft
	harness.post("/drafts", siteapi.VLLMConversionRequest{Repository: "Qwen/Qwen3-8B", Token: testToken}, &draft)
	for _, file := range draft.Files {
		if file.Name == "model.safetensors" || file.Name == "modeling.py" {
			t.Errorf("%s was fetched", file.Name)
		}
	}
	if received := harness.applyExisting("old", draft.ID, nil); received.status != http.StatusOK {
		t.Fatalf("%d %s", received.status, received.body)
	}
	if model := harness.model("old-vllm"); model.Snapshot.Repository != "Qwen/Qwen3-8B" || model.Snapshot.Revision != testCommit {
		t.Fatalf("snapshot = %#v", model.Snapshot)
	}
	if len(harness.downloader.createdJobs()) != 0 {
		t.Fatal("a model download was started")
	}
	if strings.Contains(harness.logs.String(), testToken) {
		t.Fatal("the token is in the log")
	}
}

func TestNothingIsOfferedWithoutAReadyVLLM(t *testing.T) {
	for _, state := range []string{vllm.LifecycleInitializing, vllm.LifecycleFailed, vllm.LifecycleNeedsInit} {
		harness := newHarness(t, &fakeVLLM{state: vllm.State{LifecycleState: state}})
		harness.writeConfig("old", harness.configFor(ggufFile(t, harness.models, "a.gguf", "qwen3", 2), ""))
		for _, path := range []string{"/preview", "/apply"} {
			if received := harness.post(path, siteapi.VLLMConversionRequest{Config: "old"}, nil); received.status != http.StatusConflict || received.code != "vllm_not_ready" {
				t.Errorf("%s with vLLM %s: %d %s", path, state, received.status, received.body)
			}
		}
	}
}

func TestPreviewWritesNothing(t *testing.T) {
	harness := newHarness(t, vllmFor("cuda", "0.0.5"))
	harness.writeConfig("old", harness.configFor(ggufFile(t, harness.models, "a.gguf", "qwen3", 2), ""))
	harness.preview(siteapi.VLLMConversionRequest{Config: "old", Repository: "Qwen/Qwen3-8B"})
	if configs, _ := os.ReadDir(harness.deps.configDir); len(configs) != 1 {
		t.Fatalf("configs = %v", configs)
	}
	if left, _ := os.ReadDir(filepath.Join(harness.dataDir, "model-files", ".drafts")); len(left) != 0 {
		t.Fatalf("drafts left behind: %v", left)
	}
}
