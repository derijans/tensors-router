package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRealtimeConfigServesRealtimeWithoutVoiceLane(t *testing.T) {
	model := resolveSingleConfig(t, `{"backend_mode":"llama_sdcpp","model_param":"lfm3-audio.gguf","mmproj":"lfm3-audio-mmproj.gguf","realtime":true}`)
	if !model.Capabilities.ServesRealtime() {
		t.Fatalf("realtime config did not advertise realtime: %#v", model.Capabilities.Voice)
	}
	if model.HasVoice {
		t.Fatal("a realtime-only config must not claim the voice lane, or a voice runtime would start for it")
	}
	if model.Capabilities.Voice.WhisperModel != "" || model.Capabilities.Voice.TTSModel != "" {
		t.Fatalf("realtime-only voice capability carries speech models: %#v", model.Capabilities.Voice)
	}
}

func TestRealtimeFlagJoinsExistingVoiceCapability(t *testing.T) {
	model := resolveSingleConfig(t, `{"backend_mode":"llama_sdcpp","model_param":"lfm3-audio.gguf","mmproj":"lfm3-audio-mmproj.gguf","whispermodel":"whisper.bin","realtime":true}`)
	if !model.Capabilities.ServesRealtime() || model.Capabilities.Voice.WhisperModel != "whisper.bin" {
		t.Fatalf("realtime flag lost the existing voice capability: %#v", model.Capabilities.Voice)
	}
}

func TestConfigWithoutRealtimeDoesNotServeRealtime(t *testing.T) {
	model := resolveSingleConfig(t, `{"backend_mode":"llama_sdcpp","model_param":"text.gguf","mmproj":"vision.gguf"}`)
	if model.Capabilities.ServesRealtime() || model.Capabilities.Voice != nil {
		t.Fatalf("config without realtime advertised voice: %#v", model.Capabilities.Voice)
	}
}

func resolveSingleConfig(t *testing.T, content string) Model {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "model.kcpps"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	model, ok, err := New(dir).Resolve("model")
	if err != nil || !ok {
		t.Fatalf("resolve model: ok=%v err=%v", ok, err)
	}
	return model
}
