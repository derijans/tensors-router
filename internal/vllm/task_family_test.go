package vllm

import "testing"

func TestClassifyTaskGroupsEveryKnownSpelling(t *testing.T) {
	tests := []struct {
		task string
		want TaskFamily
	}{
		{"generate", TaskFamilyGeneration},
		{"generation", TaskFamilyGeneration},
		{"text", TaskFamilyGeneration},
		{"chat", TaskFamilyGeneration},
		{"multimodal", TaskFamilyGeneration},
		{"generative_scoring", TaskFamilyGeneration},
		{" Generate ", TaskFamilyGeneration},
		{"embed", TaskFamilyPooling},
		{"embedding", TaskFamilyPooling},
		{"embeddings", TaskFamilyPooling},
		{"classify", TaskFamilyPooling},
		{"classification", TaskFamilyPooling},
		{"score", TaskFamilyPooling},
		{"scoring", TaskFamilyPooling},
		{"reward", TaskFamilyPooling},
		{"rerank", TaskFamilyPooling},
		{"pooling", TaskFamilyPooling},
		{"token_embed", TaskFamilyPooling},
		{"token_classify", TaskFamilyPooling},
		{"TOKEN_EMBED", TaskFamilyPooling},
		{"speech", TaskFamilySpeech},
		{"transcription", TaskFamilySpeech},
		{"translation", TaskFamilySpeech},
		{"realtime", TaskFamilySpeech},
		{"", TaskFamilyUnknown},
		{"auto", TaskFamilyUnknown},
		{"draft", TaskFamilyUnknown},
	}
	for _, test := range tests {
		if got := ClassifyTask(test.task); got != test.want {
			t.Errorf("ClassifyTask(%q) = %d, want %d", test.task, got, test.want)
		}
	}
}

func TestTaskServesEmbeddingsIncludesTokenEmbeddings(t *testing.T) {
	tests := []struct {
		task     string
		embedded bool
		sequence bool
	}{
		{"embed", true, true},
		{"Embedding", true, true},
		{"embeddings", true, true},
		{"token_embed", true, false},
		{"token_classify", false, false},
		{"pooling", false, false},
		{"generate", false, false},
	}
	for _, test := range tests {
		if got := TaskServesEmbeddings(test.task); got != test.embedded {
			t.Errorf("TaskServesEmbeddings(%q) = %t, want %t", test.task, got, test.embedded)
		}
		if got := TaskServesSequenceEmbeddings(test.task); got != test.sequence {
			t.Errorf("TaskServesSequenceEmbeddings(%q) = %t, want %t", test.task, got, test.sequence)
		}
	}
}
