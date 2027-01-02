package vllmconvert

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/downloader"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

const awqRepository = "Qwen/Qwen3-8B-AWQ"

func harnessWithOldConfig(t *testing.T, service *fakeVLLM) *harness {
	t.Helper()
	harness := newHarness(t, service)
	harness.writeConfig("old", harness.configFor(ggufFile(t, harness.models, "a.gguf", "llama", 2), `,"contextsize":8192,"password":"hunter2"`))
	return harness
}

func (harness *harness) startDownload(change func(*siteapi.VLLMConversionRequest)) answer {
	harness.t.Helper()
	preview := harness.preview(siteapi.VLLMConversionRequest{Config: "old", Repository: awqRepository, Token: testToken})
	request := siteapi.VLLMConversionRequest{Config: "old", Repository: awqRepository, Revision: preview.Download.Commit, Token: testToken, ConfigSHA256: preview.ConfigSHA256, Name: preview.Name}
	if change != nil {
		change(&request)
	}
	return harness.post("/apply", request, nil)
}

func (harness *harness) waitForJob() {
	harness.t.Helper()
	harness.eventually("the download job", func() bool { return len(harness.downloader.createdJobs()) == 1 })
}

func (harness *harness) waitingFiles() []string {
	files, err := filepath.Glob(filepath.Join(harness.dataDir, "model-files", ".waiting", "*.json"))
	if err != nil {
		harness.t.Fatal(err)
	}
	return files
}

func TestConfigAppearsOnlyAfterACompleteDownload(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	old := harness.readConfig("old")
	if received := harness.startDownload(nil); received.status != http.StatusOK {
		t.Fatalf("%d %s", received.status, received.body)
	}
	harness.waitForJob()
	harness.eventually("the progress", func() bool {
		waiting := harness.waiting()
		return len(waiting) == 1 && waiting[0].State == siteapi.WaitingDownloading && waiting[0].CompletedBytes == 40
	})
	for _, state := range []downloader.JobState{downloader.JobPaused, downloader.JobFailed, downloader.JobRunning} {
		harness.downloader.setJob(state, "")
		harness.eventually("the state "+string(state), func() bool {
			return harness.waiting()[0].State == map[downloader.JobState]string{downloader.JobPaused: siteapi.WaitingPaused, downloader.JobFailed: siteapi.WaitingFailed, downloader.JobRunning: siteapi.WaitingDownloading}[state]
		})
		if harness.readConfig("old-vllm") != "" {
			t.Fatalf("the config exists although the job is %s", state)
		}
	}

	harness.downloader.setJob(downloader.JobCompleted, treeDigest)
	harness.eventually("the new config", func() bool { return harness.readConfig("old-vllm") != "" })

	model := harness.model("old-vllm")
	wantFolder, err := downloader.SnapshotDirectory(harness.downloader.storage, awqRepository, testCommit)
	if err != nil {
		t.Fatal(err)
	}
	if model.Snapshot != (vllm.SnapshotIdentity{Repository: awqRepository, Revision: testCommit, Path: wantFolder, TreeDigest: treeDigest}) || model.GGUF != nil || model.Settings.MaxModelLength != 4096 {
		t.Fatalf("model = %#v", model)
	}
	if harness.readConfig("old") != old {
		t.Fatal("the old config was changed")
	}
	harness.eventually("the end of the waiting conversion", func() bool {
		waiting := harness.waiting()
		return len(harness.waitingFiles()) == 0 && waiting[0].State == siteapi.WaitingDone
	})
}

func TestDownloadUsesTheCommitOfThePreview(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	received := harness.startDownload(func(*siteapi.VLLMConversionRequest) {
		harness.downloader.mu.Lock()
		harness.downloader.commit = strings.Repeat("f", 40)
		harness.downloader.mu.Unlock()
	})
	if received.status != http.StatusOK {
		t.Fatalf("%d %s", received.status, received.body)
	}
	harness.waitForJob()
	if job := harness.downloader.createdJobs()[0]; job.Revision != testCommit || job.Mode != "snapshot" {
		t.Fatalf("job = %#v", job)
	}
	if received := harness.startDownload(func(request *siteapi.VLLMConversionRequest) { request.Revision = "main"; request.Name = "other" }); received.status != http.StatusBadRequest {
		t.Fatalf("a branch was accepted: %d %s", received.status, received.body)
	}
}

func TestWaitingConversionSurvivesARestartAndWritesOneConfig(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	harness.startDownload(nil)
	harness.waitForJob()
	harness.eventually("the stored job", func() bool {
		files := harness.waitingFiles()
		if len(files) != 1 {
			return false
		}
		content, err := os.ReadFile(files[0])
		return err == nil && strings.Contains(string(content), "job-1")
	})
	content, err := os.ReadFile(harness.waitingFiles()[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{testToken, "hunter2"} {
		if strings.Contains(string(content), secret) || strings.Contains(harness.logs.String(), secret) {
			t.Fatalf("%q was stored or logged", secret)
		}
	}
	harness.stop()
	harness.writeConfig("old", `{"model_param":"/changed.gguf"}`)
	harness.writeConfig("old-vllm", `{"model_param":"/someone-was-faster.gguf"}`)
	harness.downloader.setJob(downloader.JobCompleted, treeDigest)

	harness.start()
	harness.eventually("the new config", func() bool { return harness.readConfig("old-vllm-2") != "" })

	if harness.model("old-vllm-2").Settings.MaxModelLength != 4096 {
		t.Fatal("the settings confirmed before the restart were lost")
	}
	if !strings.Contains(harness.readConfig("old-vllm"), "someone-was-faster") || harness.readConfig("old-vllm-3") != "" {
		t.Fatal("a config was overwritten or written twice")
	}
	if len(harness.downloader.createdJobs()) != 1 {
		t.Fatalf("jobs = %v", harness.downloader.createdJobs())
	}
}

func TestConfigWrittenJustBeforeACrashIsNotWrittenAgain(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	harness.startDownload(nil)
	harness.waitForJob()
	harness.eventually("the stored job", func() bool {
		files := harness.waitingFiles()
		if len(files) != 1 {
			return false
		}
		content, err := os.ReadFile(files[0])
		return err == nil && strings.Contains(string(content), "job-1")
	})
	stored := harness.waitingFiles()[0]
	waitingContent, err := os.ReadFile(stored)
	if err != nil {
		t.Fatal(err)
	}
	harness.downloader.setJob(downloader.JobCompleted, treeDigest)
	harness.eventually("the end of the conversion", func() bool { return len(harness.waitingFiles()) == 0 })
	harness.stop()
	if err := os.WriteFile(stored, waitingContent, 0o600); err != nil {
		t.Fatal(err)
	}

	harness.start()
	harness.eventually("the end of the repeated conversion", func() bool { return len(harness.waitingFiles()) == 0 })

	if harness.readConfig("old-vllm") == "" || harness.readConfig("old-vllm-2") != "" {
		t.Fatal("the config must exist exactly once")
	}
}

func TestCancelledDownloadLeavesNoConfig(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	harness.startDownload(nil)
	harness.waitForJob()
	harness.eventually("the job in the list", func() bool { return harness.waiting()[0].JobID != "" })

	if received := harness.post("/waiting/cancel", siteapi.VLLMConversionRequest{WaitingID: harness.waiting()[0].ID}, nil); received.status != http.StatusOK {
		t.Fatalf("%d %s", received.status, received.body)
	}
	harness.downloader.setJob(downloader.JobCompleted, treeDigest)

	harness.eventually("the end", func() bool { return len(harness.waiting()) == 0 && len(harness.waitingFiles()) == 0 })
	if harness.readConfig("old-vllm") != "" || len(harness.downloader.cancelled) != 1 {
		t.Fatalf("config %q, cancelled %v", harness.readConfig("old-vllm"), harness.downloader.cancelled)
	}
}

func TestCompleteSnapshotIsUsedWithoutADownload(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	harness.downloader.complete = &downloader.CompleteSnapshot{Folder: filepath.Join(harness.models, "snapshot"), TreeSHA256: treeDigest}
	harness.startDownload(nil)
	harness.eventually("the new config", func() bool { return harness.readConfig("old-vllm") != "" })
	if len(harness.downloader.createdJobs()) != 0 {
		t.Fatal("the model was downloaded again")
	}
}

func TestDownloadThatCannotStartIsTriedAgain(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cuda", "0.0.5"))
	harness.downloader.createFail = errors.New("Hugging Face is unreachable")
	harness.startDownload(nil)
	harness.eventually("the error", func() bool { return strings.Contains(harness.waiting()[0].Error, "unreachable") })
	harness.downloader.mu.Lock()
	harness.downloader.createFail = nil
	harness.downloader.mu.Unlock()
	harness.waitForJob()
}

func TestRepositoriesThatDoNotFitAreRefused(t *testing.T) {
	for name, test := range map[string]struct {
		change   func(*fakeDownloader)
		service  *fakeVLLM
		code     string
		override bool
	}{
		"bnb": {func(fake *fakeDownloader) {
			fake.files["config.json"] = `{"quantization_config":{"quant_method":"bitsandbytes"}}`
		}, vllmFor("cuda", ""), "incompatible_model", true},
		"AWQ on AMD": {func(fake *fakeDownloader) {
			fake.files["config.json"] = `{"quantization_config":{"quant_method":"awq"}}`
		}, vllmFor("rocm", ""), "incompatible_model", true},
		"only GGUF":        {func(fake *fakeDownloader) { delete(fake.files, "model.safetensors"); fake.files["a.gguf"] = "x" }, vllmFor("cuda", ""), "conversion_blocked", false},
		"no tokenizer":     {func(fake *fakeDownloader) { delete(fake.files, "tokenizer.json") }, vllmFor("cuda", ""), "conversion_blocked", false},
		"not enough space": {func(fake *fakeDownloader) { fake.freeBytes = 10 }, vllmFor("cuda", ""), "conversion_blocked", false},
	} {
		t.Run(name, func(t *testing.T) {
			harness := harnessWithOldConfig(t, test.service)
			test.change(harness.downloader)
			if received := harness.startDownload(nil); received.code != test.code {
				t.Fatalf("%d %s", received.status, received.body)
			}
			received := harness.startDownload(func(request *siteapi.VLLMConversionRequest) { request.AllowIncompatible = true })
			if (received.status == http.StatusOK) != test.override {
				t.Fatalf("with the override: %d %s", received.status, received.body)
			}
		})
	}
}

func TestMemoryOfACPUInstallationIsLimited(t *testing.T) {
	harness := harnessWithOldConfig(t, vllmFor("cpu", ""))
	preview := harness.preview(siteapi.VLLMConversionRequest{Config: "old", Repository: awqRepository})
	if preview.MemoryShare <= 0 || preview.MemoryShare > 0.75 {
		t.Fatalf("suggested share = %v with 12 of 16 GB free", preview.MemoryShare)
	}
	harness.startDownload(nil)
	harness.waitForJob()
	harness.downloader.setJob(downloader.JobCompleted, treeDigest)
	harness.eventually("the new config", func() bool { return harness.readConfig("old-vllm") != "" })
	if share := harness.model("old-vllm").Settings.GPUUtilization; share != preview.MemoryShare {
		t.Fatalf("share = %v, want %v", share, preview.MemoryShare)
	}
}

func TestSuggestedMemoryShareNeverExceedsWhatIsFree(t *testing.T) {
	for _, test := range []struct {
		weights int64
		memory  SystemMemory
		want    float64
	}{
		{0, SystemMemory{TotalMB: 8192, FreeMB: 8000}, 0.5},
		{100 << 30, SystemMemory{TotalMB: 65536, FreeMB: 32768}, 0.45},
		{0, SystemMemory{TotalMB: 8192, FreeMB: 0}, 0.05},
	} {
		if share := suggestedMemoryShare(test.weights, test.memory); share != test.want {
			t.Errorf("%d bytes with %+v: %v, want %v", test.weights, test.memory, share, test.want)
		}
	}
}
