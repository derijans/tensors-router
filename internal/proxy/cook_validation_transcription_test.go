package proxy

import (
	"encoding/json"
	"testing"

	"tensors-router/internal/cook"
)

func TestValidateKoboldTranscriptionRejectsAlignerWithoutModel(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindVoice}}}
	issues := validateKoboldTranscription(group, cookNodeFacts{backendMode: BackendModeKobold}, cook.Options{"transcribealigner": json.RawMessage(`"aligner.gguf"`)})
	if len(issues) != 1 || issues[0].Code != "kobold_transcribe_aligner_requires_model" || issues[0].Field != "transcribealigner" || issues[0].Severity != "error" {
		t.Fatalf("aligner without a transcription model was not rejected: %#v", issues)
	}
}

func TestValidateKoboldTranscriptionAcceptsAlignerWithEitherModelKey(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindVoice}}}
	kobold := cookNodeFacts{backendMode: BackendModeKobold}
	for _, modelKey := range []string{"whispermodel", "transcribemodel"} {
		options := cook.Options{modelKey: json.RawMessage(`"asr.gguf"`), "transcribealigner": json.RawMessage(`"aligner.gguf"`)}
		if issues := validateKoboldTranscription(group, kobold, options); len(issues) != 0 {
			t.Fatalf("%s with an aligner was rejected: %#v", modelKey, issues)
		}
	}
}

func TestValidateKoboldTranscriptionAcceptsAlignerWithRawFileModel(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindVoice, Source: cook.SourceFile, FilePath: "C:/models/asr.gguf", OptionKey: "transcribemodel"}}}
	issues := validateKoboldTranscription(group, cookNodeFacts{backendMode: BackendModeKobold}, cook.Options{"transcribealigner": json.RawMessage(`"aligner.gguf"`)})
	if len(issues) != 0 {
		t.Fatalf("aligner with a raw-file transcription model was rejected: %#v", issues)
	}
}

func TestValidateKoboldTranscriptionRejectsConflictingModelKeys(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindVoice}}}
	kobold := cookNodeFacts{backendMode: BackendModeKobold}
	conflicting := cook.Options{"whispermodel": json.RawMessage(`"whisper.bin"`), "transcribemodel": json.RawMessage(`"asr.gguf"`)}
	issues := validateKoboldTranscription(group, kobold, conflicting)
	if len(issues) != 1 || issues[0].Code != "kobold_transcription_model_conflict" || issues[0].Severity != "error" {
		t.Fatalf("different whispermodel and transcribemodel were not rejected: %#v", issues)
	}
	same := cook.Options{"whispermodel": json.RawMessage(`"asr.gguf"`), "transcribemodel": json.RawMessage(`" asr.gguf "`)}
	if issues := validateKoboldTranscription(group, kobold, same); len(issues) != 0 {
		t.Fatalf("matching whispermodel and transcribemodel were rejected: %#v", issues)
	}
}

func TestValidateKoboldTranscriptionIgnoresOtherBackends(t *testing.T) {
	group := cookGroup{nodeID: "node-a", components: []cook.Component{{Kind: cook.KindVoice}}}
	options := cook.Options{"transcribealigner": json.RawMessage(`"aligner.gguf"`)}
	if issues := validateKoboldTranscription(group, cookNodeFacts{backendMode: BackendModeLlamaSDCPP}, options); len(issues) != 0 {
		t.Fatalf("llama_sdcpp transcription keys belong to option support validation: %#v", issues)
	}
}
