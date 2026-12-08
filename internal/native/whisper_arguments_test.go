package native

import (
	"strings"
	"testing"

	"tensors-router/internal/catalog"
)

func TestWhisperCPPLoadsTranscribeModel(t *testing.T) {
	args, err := RuntimeArgumentsForTest(catalog.RuntimeConfig{TranscribeModel: "whisper-large.bin"}, "whispercpp")
	if err != nil {
		t.Fatal(err)
	}
	if !containsSequence(args, "--model", "whisper-large.bin") {
		t.Fatalf("a transcribemodel-only config must load its model, got %#v", args)
	}
}

func TestWhisperCPPPrefersTranscribeModelOverWhisperModel(t *testing.T) {
	args, err := RuntimeArgumentsForTest(catalog.RuntimeConfig{WhisperModel: "old.bin", TranscribeModel: "new.bin"}, "whispercpp")
	if err != nil {
		t.Fatal(err)
	}
	if !containsSequence(args, "--model", "new.bin") || containsArgument(args, "old.bin") {
		t.Fatalf("transcribemodel must win over whispermodel, got %#v", args)
	}
}

func TestWhisperCPPWithoutTranscriptionModelNamesBothKeys(t *testing.T) {
	_, err := RuntimeArgumentsForTest(catalog.RuntimeConfig{}, "whispercpp")
	if err == nil || !strings.Contains(err.Error(), "whispermodel") || !strings.Contains(err.Error(), "transcribemodel") {
		t.Fatalf("missing transcription model error must name both keys, got %v", err)
	}
}
