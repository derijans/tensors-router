package vllm

import "strings"

type TaskFamily int

const (
	TaskFamilyUnknown TaskFamily = iota
	TaskFamilyGeneration
	TaskFamilyPooling
	TaskFamilySpeech
)

const (
	DefaultTask = "generate"

	tokenEmbeddingTask = "token_embed"
)

var taskFamilies = map[string]TaskFamily{
	"generate":           TaskFamilyGeneration,
	"generation":         TaskFamilyGeneration,
	"text":               TaskFamilyGeneration,
	"chat":               TaskFamilyGeneration,
	"multimodal":         TaskFamilyGeneration,
	"generative_scoring": TaskFamilyGeneration,
	"embed":              TaskFamilyPooling,
	"embedding":          TaskFamilyPooling,
	"embeddings":         TaskFamilyPooling,
	"classify":           TaskFamilyPooling,
	"classification":     TaskFamilyPooling,
	"score":              TaskFamilyPooling,
	"scoring":            TaskFamilyPooling,
	"reward":             TaskFamilyPooling,
	"rerank":             TaskFamilyPooling,
	"pooling":            TaskFamilyPooling,
	tokenEmbeddingTask:   TaskFamilyPooling,
	"token_classify":     TaskFamilyPooling,
	"speech":             TaskFamilySpeech,
	"transcription":      TaskFamilySpeech,
	"translation":        TaskFamilySpeech,
	"realtime":           TaskFamilySpeech,
}

func ClassifyTask(task string) TaskFamily {
	return taskFamilies[normalizedTask(task)]
}

func TaskServesEmbeddings(task string) bool {
	return TaskServesSequenceEmbeddings(task) || normalizedTask(task) == tokenEmbeddingTask
}

func TaskServesSequenceEmbeddings(task string) bool {
	switch normalizedTask(task) {
	case "embed", "embedding", "embeddings":
		return true
	default:
		return false
	}
}

func normalizedTask(task string) string {
	return strings.ToLower(strings.TrimSpace(task))
}
