package catalog

import "testing"

func TestTranscribeModelOnlyConfigHasVoiceCapability(t *testing.T) {
	model := resolveSingleConfig(t, `{"transcribemodel":"qwen3-asr.gguf"}`)
	if !model.HasVoice {
		t.Fatal("a config saved by KoboldCpp v1.125.1+ with only transcribemodel lost its voice lane")
	}
	if model.Capabilities.Voice == nil || model.Capabilities.Voice.WhisperModel != "qwen3-asr.gguf" {
		t.Fatalf("transcription model is not advertised: %#v", model.Capabilities.Voice)
	}
}

func TestTranscribeModelWinsOverWhisperModel(t *testing.T) {
	model := resolveSingleConfig(t, `{"whispermodel":"old-whisper.bin","transcribemodel":"new-asr.gguf"}`)
	if model.Capabilities.Voice == nil || model.Capabilities.Voice.WhisperModel != "new-asr.gguf" {
		t.Fatalf("KoboldCpp loads transcribemodel when both keys are set: %#v", model.Capabilities.Voice)
	}
}

func TestWhisperModelStillServesTranscription(t *testing.T) {
	model := resolveSingleConfig(t, `{"whispermodel":"whisper.bin","transcribemodel":"  "}`)
	if model.Capabilities.Voice == nil || model.Capabilities.Voice.WhisperModel != "whisper.bin" {
		t.Fatalf("a blank transcribemodel must fall back to whispermodel: %#v", model.Capabilities.Voice)
	}
}

func TestTranscribeAlignerIsAdvertised(t *testing.T) {
	model := resolveSingleConfig(t, `{"transcribemodel":"qwen3-asr.gguf","transcribealigner":" qwen3-aligner.gguf "}`)
	if model.Capabilities.Voice == nil || model.Capabilities.Voice.TranscribeAligner != "qwen3-aligner.gguf" {
		t.Fatalf("transcription aligner is not advertised: %#v", model.Capabilities.Voice)
	}
}

func TestTranscriptionFilesJoinModelReferenceHash(t *testing.T) {
	hashFile := func(path string) (string, bool) { return "hash-of-" + path, true }
	for _, key := range []string{"transcribemodel", "transcribealigner"} {
		first := ModelReferenceHash([]byte(`{"`+key+`":"first.gguf"}`), hashFile)
		second := ModelReferenceHash([]byte(`{"`+key+`":"second.gguf"}`), hashFile)
		if first == "" || first == second {
			t.Fatalf("%s file content must change the model reference hash: %q %q", key, first, second)
		}
	}
}

func TestPortableTranscribeModelCountsAsVoice(t *testing.T) {
	hash := "0000000000000000000000000000000000000000000000000000000000000001"
	model := resolveSingleConfig(t, `{"transcribemodel":"hf://org/asr@0123456789abcdef0123456789abcdef01234567/asr.gguf","transcribemodel_hash":"`+hash+`"}`)
	if !model.HasVoice {
		t.Fatal("a portable transcribemodel reference must keep the voice lane")
	}
}
