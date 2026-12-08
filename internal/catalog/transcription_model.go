package catalog

import "strings"

func (metadata RuntimeConfig) TranscriptionModelPath() string {
	if transcribeModel := strings.TrimSpace(metadata.TranscribeModel); transcribeModel != "" {
		return transcribeModel
	}
	return strings.TrimSpace(metadata.WhisperModel)
}
