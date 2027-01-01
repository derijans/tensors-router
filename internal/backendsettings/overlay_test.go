package backendsettings

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tensors-router/internal/config"
)

func wrapperOnThisSystem(name string) string {
	return filepath.Join(os.TempDir(), "wrappers", name)
}

func configWithEverySettingChanged() config.Config {
	cfg := config.Defaults()
	cfg.Backend.Mode = "llama_sdcpp"
	cfg.Kobold.BackendURL = "http://127.0.0.1:6001"
	cfg.Kobold.DataDir = "./state/kobold data"
	cfg.Kobold.Multiuser = 7
	cfg.Kobold.ExtraArgs = []string{"--threads", "4", `--note="a, b"`, ""}
	cfg.Kobold.Quiet = false
	cfg.Kobold.SkipLauncher = false
	cfg.Kobold.NoModel = false
	cfg.Kobold.HideWindow = false
	cfg.Kobold.WrapperPath = wrapperOnThisSystem("kobold.exe")
	cfg.Llama = changedServer(cfg.Llama, "http://127.0.0.1:6002", "./state/llama", "--parallel", "2")
	cfg.SDCPP = changedServer(cfg.SDCPP, "http://127.0.0.1:0", "./state/sdcpp", "--verbose")
	cfg.WhisperCPP = changedServer(cfg.WhisperCPP, "http://localhost:6004", "./state/whisper", "--language", "auto")
	cfg.VLLM = changedVLLM(cfg.VLLM)
	return cfg
}

func changedServer(server config.NativeServerConfig, backendURL string, dataDir string, extraArgs ...string) config.NativeServerConfig {
	server.BackendURL = backendURL
	server.DataDir = dataDir
	server.ExtraArgs = extraArgs
	server.HideWindow = false
	server.WrapperPath = wrapperOnThisSystem("server.exe")
	return server
}

func TestImportThenOverlayRestoresEverySetting(t *testing.T) {
	source := configWithEverySettingChanged()
	defaults := config.Defaults()
	for _, field := range Fields() {
		if field.Read(source) == field.Read(defaults) {
			t.Fatalf("%s still has its default, so losing it would go unnoticed", field.Key)
		}
	}
	imported, err := ImportFrom(source)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Overlay(defaults, imported.Values)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored, source) {
		t.Fatalf("restored configuration differs\n got %#v\nwant %#v", restored, source)
	}
}

func TestOverlayKeepsWhatTheDatabaseDoesNotDecide(t *testing.T) {
	file := config.Defaults()
	file.Kobold.BinaryPath = "./my/koboldcpp"
	file.Kobold.EmbeddingsBackendURL = "http://0.0.0.0:9000"
	effective, err := Overlay(file, Values{"kobold.multiuser": "3", "future.setting": "from a newer router"})
	if err != nil {
		t.Fatal(err)
	}
	if effective.Kobold.BinaryPath != "./my/koboldcpp" || effective.Kobold.Multiuser != 3 {
		t.Fatalf("kobold = %#v", effective.Kobold)
	}
	if effective.Kobold.EmbeddingsBackendURL != config.Defaults().Kobold.EmbeddingsBackendURL {
		t.Fatalf("deprecated embeddings address survived: %s", effective.Kobold.EmbeddingsBackendURL)
	}
	if file.Kobold.Multiuser != 1 {
		t.Fatal("overlay changed the configuration it was given")
	}
}
