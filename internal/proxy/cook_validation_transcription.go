package proxy

import (
	"encoding/json"
	"strings"

	"tensors-router/internal/cook"
)

func validateKoboldTranscription(group cookGroup, fact cookNodeFacts, options cook.Options) []cook.ValidationIssue {
	if fact.backendMode != BackendModeKobold {
		return nil
	}
	selected := withRawFileComponentOptions(group, selectedOptions(group, fact, options))
	whisperModel := rawTrimmedString(selected["whispermodel"])
	transcribeModel := rawTrimmedString(selected["transcribemodel"])
	if whisperModel != "" && transcribeModel != "" && whisperModel != transcribeModel {
		return []cook.ValidationIssue{{
			Severity: "error",
			Code:     "kobold_transcription_model_conflict",
			Message:  "KoboldCpp loads transcribemodel and ignores whispermodel when both are set; keep one transcription model.",
			NodeID:   group.nodeID,
			Field:    "transcribemodel",
		}}
	}
	if rawTrimmedString(selected["transcribealigner"]) != "" && whisperModel == "" && transcribeModel == "" {
		return []cook.ValidationIssue{{
			Severity: "error",
			Code:     "kobold_transcribe_aligner_requires_model",
			Message:  "KoboldCpp exits when transcribealigner is set without a transcription model; set transcribemodel or whispermodel.",
			NodeID:   group.nodeID,
			Field:    "transcribealigner",
		}}
	}
	return nil
}

func withRawFileComponentOptions(group cookGroup, selected cook.Options) cook.Options {
	for _, component := range group.components {
		if component.Source != cook.SourceFile || component.OptionKey == "" {
			continue
		}
		if encoded, err := json.Marshal(component.FilePath); err == nil {
			selected[component.OptionKey] = encoded
		}
	}
	return selected
}

func rawTrimmedString(value json.RawMessage) string {
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return ""
	}
	return strings.TrimSpace(text)
}
