package vllm

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSnapshotFile(t *testing.T, snapshot string, name string, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(snapshot, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func snapshotWithArchitecture(t *testing.T, architecture string) string {
	t.Helper()
	snapshot := t.TempDir()
	writeSnapshotFile(t, snapshot, "config.json", `{"architectures":["`+architecture+`"],"model_type":"x"}`)
	return snapshot
}

func TestSnapshotArchitectureReadsFirstConfigArchitecture(t *testing.T) {
	snapshot := t.TempDir()
	writeSnapshotFile(t, snapshot, "config.json", `{"architectures":["Qwen3_5ForConditionalGeneration","Other"]}`)
	architecture, err := SnapshotArchitecture(snapshot, ReadConfigArchitecture)
	if err != nil || architecture != "Qwen3_5ForConditionalGeneration" {
		t.Fatalf("architecture=%q err=%v", architecture, err)
	}
}

func TestSnapshotArchitectureTreatsDecisionConfigAsDecisionThree(t *testing.T) {
	snapshot := snapshotWithArchitecture(t, "Qwen3_5Model")
	writeSnapshotFile(t, snapshot, "decision_config.json", `{}`)
	architecture, err := SnapshotArchitecture(snapshot, ReadConfigArchitecture)
	if err != nil || architecture != DecisionThreeArchitecture {
		t.Fatalf("architecture=%q err=%v, want %q", architecture, err, DecisionThreeArchitecture)
	}
}

func TestSnapshotArchitectureRejectsUnreadableSnapshots(t *testing.T) {
	malformed := t.TempDir()
	writeSnapshotFile(t, malformed, "config.json", `{"architectures":`)
	noArchitectures := t.TempDir()
	writeSnapshotFile(t, noArchitectures, "config.json", `{"architectures":[]}`)
	directoryConfig := t.TempDir()
	if err := os.Mkdir(filepath.Join(directoryConfig, "config.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"empty path":       "",
		"missing config":   t.TempDir(),
		"malformed config": malformed,
		"no architectures": noArchitectures,
		"config directory": directoryConfig,
	}
	for name, snapshot := range cases {
		if architecture, err := SnapshotArchitecture(snapshot, ReadConfigArchitecture); err == nil {
			t.Fatalf("%s: architecture=%q, want an error", name, architecture)
		}
	}
}

func TestReadConfigArchitectureRejectsOversizedConfig(t *testing.T) {
	snapshot := t.TempDir()
	oversized := make([]byte, maximumModelConfigBytes+1)
	for index := range oversized {
		oversized[index] = ' '
	}
	writeSnapshotFile(t, snapshot, "config.json", string(oversized))
	if _, err := ReadConfigArchitecture(SnapshotConfigPath(snapshot)); err == nil {
		t.Fatal("oversized config.json was read")
	}
}

func TestResolveModelPathKeepsAbsoluteAndJoinsRelativePaths(t *testing.T) {
	directory := t.TempDir()
	absolute := filepath.Join(directory, "snapshot")
	if resolved := ResolveModelPath(filepath.Join(directory, "configs"), absolute); resolved != absolute {
		t.Fatalf("absolute path resolved to %q", resolved)
	}
	if resolved := ResolveModelPath(directory, " snapshot "); resolved != absolute {
		t.Fatalf("relative path resolved to %q, want %q", resolved, absolute)
	}
}
