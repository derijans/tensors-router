package gguf

import (
	"bytes"
	"testing"
)

func decisionHeader() *headerBuilder {
	return (&headerBuilder{}).
		stringValue("lfm2.decision.type", "lfm2-d1").
		stringValue("general.architecture", "lfm2").
		uint32Value("lfm2.block_count", 16)
}

func readDecisionType(t *testing.T, header *headerBuilder) string {
	t.Helper()
	metadata, err := ReadMetadata(bytes.NewReader(header.bytes()), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return metadata.DecisionType
}

func TestReadMetadataResolvesDecisionTypeWrittenBeforeArchitecture(t *testing.T) {
	if decisionType := readDecisionType(t, decisionHeader()); decisionType != "lfm2-d1" {
		t.Fatalf("decision type=%q, want lfm2-d1", decisionType)
	}
}

func TestReadMetadataIgnoresDecisionTypeOfAnotherArchitecture(t *testing.T) {
	header := (&headerBuilder{}).
		stringValue("llama.decision.type", "clef").
		stringValue("general.architecture", "qwen3")
	if decisionType := readDecisionType(t, header); decisionType != "" {
		t.Fatalf("decision type=%q leaked from another architecture", decisionType)
	}
}

func TestReadMetadataWithoutDecisionTypeIsNotADecisionModel(t *testing.T) {
	if decisionType := readDecisionType(t, llamaHeader()); decisionType != "" {
		t.Fatalf("decision type=%q for a plain text model", decisionType)
	}
}
