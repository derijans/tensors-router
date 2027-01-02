package vllmmodelfiles

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"tensors-router/internal/gguf"
)

const maximumConfigBytes = 1 << 20

type Facts struct {
	Architecture        string
	Layers              int64
	EmbeddingSize       int64
	TokenCount          int64
	ContextLimit        int
	SeesImages          bool
	QuantizationMethod  string
	CompressionFormat   string
	HasTokenizer        bool
	HasChatTemplate     bool
	HasGenerationConfig bool
}

type quantizationFields struct {
	Method string `json:"quant_method"`
	Format string `json:"format"`
}

type modelFields struct {
	Layers         int64               `json:"num_hidden_layers"`
	LayersGPT2     int64               `json:"n_layer"`
	Embedding      int64               `json:"hidden_size"`
	EmbeddingGPT2  int64               `json:"n_embd"`
	Vocabulary     int64               `json:"vocab_size"`
	Context        int                 `json:"max_position_embeddings"`
	ContextGPT2    int                 `json:"n_positions"`
	ContextMPT     int                 `json:"max_seq_len"`
	Quantization   *quantizationFields `json:"quantization_config"`
	AppleQuantized json.RawMessage     `json:"quantization"`
}

type modelConfig struct {
	modelFields
	Architectures []string        `json:"architectures"`
	Text          *modelFields    `json:"text_config"`
	Vision        json.RawMessage `json:"vision_config"`
}

func ReadFacts(files fs.FS, names []string) (Facts, error) {
	content, err := readBounded(files, modelConfigName, maximumConfigBytes)
	if err != nil {
		return Facts{}, fmt.Errorf("read config.json: %w", err)
	}
	facts, err := ParseModelConfig(content)
	if err != nil {
		return Facts{}, err
	}
	facts.HasTokenizer = hasTokenizer(names)
	facts.HasGenerationConfig = slices.Contains(names, generationConfigName)
	facts.HasChatTemplate = hasChatTemplate(files, names)
	return facts, nil
}

func ParseModelConfig(content []byte) (Facts, error) {
	var config modelConfig
	if err := json.Unmarshal(content, &config); err != nil {
		return Facts{}, fmt.Errorf("config.json cannot be read: %w", err)
	}
	fields := config.modelFields
	if config.Text != nil {
		fields = config.Text.filledFrom(config.modelFields)
	}
	facts := Facts{
		Layers:        max(fields.Layers, fields.LayersGPT2),
		EmbeddingSize: max(fields.Embedding, fields.EmbeddingGPT2),
		TokenCount:    fields.Vocabulary,
		ContextLimit:  max(fields.Context, fields.ContextGPT2, fields.ContextMPT),
		SeesImages:    isSet(config.Vision),
	}
	if len(config.Architectures) > 0 {
		facts.Architecture = config.Architectures[0]
	}
	if fields.Quantization != nil {
		facts.QuantizationMethod, facts.CompressionFormat = fields.Quantization.Method, fields.Quantization.Format
	} else if isSet(fields.AppleQuantized) {
		facts.QuantizationMethod = "mlx"
	}
	return facts, nil
}

func (fields modelFields) filledFrom(outer modelFields) modelFields {
	if fields.Quantization == nil {
		fields.Quantization = outer.Quantization
	}
	if !isSet(fields.AppleQuantized) {
		fields.AppleQuantized = outer.AppleQuantized
	}
	if fields.Vocabulary == 0 {
		fields.Vocabulary = outer.Vocabulary
	}
	if fields.Context == 0 {
		fields.Context = outer.Context
	}
	return fields
}

func isSet(value json.RawMessage) bool {
	text := strings.TrimSpace(string(value))
	return text != "" && text != "null" && text != "{}"
}

func hasTokenizer(names []string) bool {
	has := func(name string) bool { return slices.Contains(names, name) }
	return has("tokenizer.json") || has("tokenizer.model") || has("vocab.json") && has("merges.txt")
}

func hasChatTemplate(files fs.FS, names []string) bool {
	if slices.Contains(names, "chat_template.jinja") || slices.Contains(names, "chat_template.json") {
		return true
	}
	content, err := readBounded(files, tokenizerConfigName, MaximumFileBytes)
	if err != nil {
		return false
	}
	var tokenizer struct {
		Template json.RawMessage `json:"chat_template"`
	}
	return json.Unmarshal(content, &tokenizer) == nil && isSet(tokenizer.Template)
}

func readBounded(files fs.FS, name string, limit int64) ([]byte, error) {
	info, err := fs.Stat(files, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%s is not a regular file of at most %d bytes", name, limit)
	}
	return fs.ReadFile(files, name)
}

func (facts Facts) DifferenceTo(model gguf.Metadata) string {
	for _, property := range []struct {
		name         string
		inGGUF, here int64
	}{
		{"layers", model.BlockCount, facts.Layers},
		{"as embedding size", model.EmbeddingLength, facts.EmbeddingSize},
		{"tokens", model.TokenCount, facts.TokenCount},
	} {
		if property.inGGUF > 0 && property.here > 0 && property.inGGUF != property.here {
			return fmt.Sprintf("config and tokenizer do not match this GGUF file: %d %s in the GGUF file, %d in config.json", property.inGGUF, property.name, property.here)
		}
	}
	return ""
}
