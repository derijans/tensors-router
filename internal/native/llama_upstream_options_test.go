package native

import (
	"reflect"
	"testing"

	"tensors-router/internal/catalog"
	"tensors-router/internal/cook"
)

const llamaServerB13030Options = "llama-server-b13030-options.txt"

var llamaTextRuntimeScenarios = map[string]string{
	"plain text model":      `{"model_param":"C:/models/text.gguf"}`,
	"legacy load flags":     `{"model_param":"C:/models/text.gguf","usemmap":true,"usemlock":true}`,
	"speculative draft":     `{"model_param":"C:/models/text.gguf","draftmodel":"C:/models/draft.gguf","draftamount":6,"draftgpulayers":20,"draft_dflash":true,"draft_dspark":true,"spec_type":"ngram-mod"}`,
	"moe expert cache":      `{"model_param":"C:/models/text.gguf","moe_cache_mib":2048,"moe_cache_cpu_share":0.25}`,
	"video projector":       `{"model_param":"C:/models/text.gguf","mmproj":"C:/models/mmproj.gguf","video_fps":2,"video_timestamp_interval":5}`,
	"text to speech":        `{"ttsmodel":"C:/models/tts.gguf","ttswavtokenizer":"C:/models/codec.gguf"}`,
	"embeddings in text":    `{"model_param":"C:/models/text.gguf","embeddingsmodel":"C:/models/embed.gguf","pooling":"mean"}`,
	"disabled switch pairs": `{"model_param":"C:/models/text.gguf","reasoning_preserve":false}`,
}

var llamaEmbeddingRuntimeScenarios = map[string]string{
	"separate on cpu": `{"embeddingsmodel":"C:/models/embed.gguf","run_embed_separate":true,"embeddingsmaxctx":512,"pooling":"cls","usemmap":true,"threads":4,"blasthreads":4,"batchsize":256,"ubatchsize":128}`,
	"separate on gpu": `{"embeddingsmodel":"C:/models/embed.gguf","run_embed_separate":true,"embeddingsgpu":true,"device":"CUDA0","splitmode":"layer","tensor_split":"1,1","maingpu":0,"rpctargets":"127.0.0.1:50052","lazy_mode":"on"}`,
}

func TestLlamaEmittedFlagsAreLlamaServerB13030Options(t *testing.T) {
	for _, definition := range cook.OptionCatalog() {
		if !isLlamaServerCatalogFlag(definition) {
			continue
		}
		key := definition.Key
		t.Run("catalog "+key, func(t *testing.T) {
			metadata := catalog.RuntimeConfig{ModelParam: "C:/models/probe.gguf"}
			field, ok := runtimeConfigField(&metadata, key)
			if !ok {
				return
			}
			setProbeValue(t, key, field)
			assertEmittedFlagsAreUpstreamOptions(t, llamaTextRuntimeArguments(t, metadata), llamaServerB13030Options)
		})
	}
	for name, raw := range llamaTextRuntimeScenarios {
		t.Run(name, func(t *testing.T) {
			metadata := decodeScenario(t, raw)
			if name == "disabled switch pairs" {
				disableEveryOptionalSwitch(&metadata)
			}
			assertEmittedFlagsAreUpstreamOptions(t, llamaTextRuntimeArguments(t, metadata), llamaServerB13030Options)
		})
	}
	for name, raw := range llamaEmbeddingRuntimeScenarios {
		t.Run(name, func(t *testing.T) {
			args, err := llamaEmbeddingArguments(decodeScenario(t, raw), llamaFullLaunchTarget())
			if err != nil {
				t.Fatal(err)
			}
			assertEmittedFlagsAreUpstreamOptions(t, args, llamaServerB13030Options)
		})
	}
}

func llamaTextRuntimeArguments(t *testing.T, metadata catalog.RuntimeConfig) []string {
	t.Helper()
	args, err := llamaArguments(metadata, llamaFullLaunchTarget())
	if err != nil {
		t.Fatal(err)
	}
	return args
}

func llamaFullLaunchTarget() launchTarget {
	return launchTarget{
		modelID:        "model",
		host:           loopbackHost,
		port:           "5002",
		mcpServersPath: "C:/router/mcp-servers.json",
		videoFFmpegDir: "C:/ffmpeg/bin",
	}
}

func decodeScenario(t *testing.T, raw string) catalog.RuntimeConfig {
	t.Helper()
	metadata, err := catalog.DecodeRuntimeConfig([]byte(raw))
	if err != nil {
		t.Fatalf("decode scenario %s: %v", raw, err)
	}
	return metadata
}

func disableEveryOptionalSwitch(metadata *catalog.RuntimeConfig) {
	fields := reflect.ValueOf(metadata).Elem()
	boolPointer := reflect.TypeFor[*bool]()
	for index := 0; index < fields.NumField(); index++ {
		if field := fields.Field(index); field.Type() == boolPointer {
			field.Set(reflect.ValueOf(new(false)))
		}
	}
}
