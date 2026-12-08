package cook

import (
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/catalog"
)

func TestWriterComposesTranscriptionRawFiles(t *testing.T) {
	for _, optionKey := range []string{"transcribemodel", "transcribealigner"} {
		dir := packageTempDir(t)
		root := packageTempDir(t)
		filePath := filepath.Join(root, optionKey+".gguf")
		if err := os.WriteFile(filePath, []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
		writer := Writer{ConfigDir: dir, FileRoots: []string{root}, Catalog: catalog.New(dir), NodeID: "node-a"}
		_, err := writer.Apply(NodeConfigRequest{
			ID:         "asr",
			Components: []Component{{Kind: KindVoice, Source: SourceFile, FilePath: filePath, OptionKey: optionKey}},
		})
		if err != nil {
			t.Fatalf("%s: %v", optionKey, err)
		}
		body := readConfigBody(t, filepath.Join(dir, "asr.kcpps"))
		if body[optionKey] != filePath {
			t.Fatalf("%s file was not composed: %#v", optionKey, body)
		}
	}
}

func TestWriterCopiesTranscriptionKeysFromVoiceConfig(t *testing.T) {
	dir := packageTempDir(t)
	if err := os.WriteFile(filepath.Join(dir, "voice.kcpps"), []byte(`{"transcribemodel":"asr.gguf","transcribealigner":"aligner.gguf"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "music.kcpps"), []byte(`{"musicdiffusion":"music-diffusion.gguf"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	writer := Writer{ConfigDir: dir, Catalog: catalog.New(dir), NodeID: "node-a"}
	_, err := writer.Apply(NodeConfigRequest{
		ID: "audio",
		Components: []Component{
			{Kind: KindMusic, Source: SourceConfig, ModelID: "music"},
			{Kind: KindVoice, Source: SourceConfig, ModelID: "voice"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := readConfigBody(t, filepath.Join(dir, "audio.kcpps"))
	if body["transcribemodel"] != "asr.gguf" || body["transcribealigner"] != "aligner.gguf" {
		t.Fatalf("voice transcription keys were not copied: %#v", body)
	}
}
