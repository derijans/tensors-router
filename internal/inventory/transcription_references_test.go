package inventory

import (
	"os"
	"path/filepath"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cluster"
)

func TestScanReferencesTranscriptionAligner(t *testing.T) {
	root := t.TempDir()
	alignerPath := filepath.Join(root, "qwen3-aligner.gguf")
	if err := os.WriteFile(alignerPath, []byte("aligner"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := Scan([]string{root}, []cluster.Model{{
		PublicID: "asr",
		Capabilities: catalog.Capabilities{
			Voice: &catalog.VoiceCapabilities{WhisperModel: filepath.Join(root, "qwen3-asr.gguf"), TranscribeAligner: alignerPath},
		},
	}}, "node-a")
	if err != nil {
		t.Fatal(err)
	}
	aligner := findFileRecord(files, alignerPath)
	if aligner == nil || !hasRole(aligner.Roles, RoleVoice) || len(aligner.ReferencedBy) != 1 || aligner.ReferencedBy[0] != "asr" {
		t.Fatalf("transcription aligner is not referenced by its config: %#v", aligner)
	}
}
