package vllm

import (
	"slices"
	"strings"
	"testing"
)

func TestBuildServeArgumentsLaunchesVLLMServeSubcommand(t *testing.T) {
	configuration := VLLMModelConfig{Snapshot: SnapshotIdentity{Path: "/models/snapshot", TreeDigest: strings.Repeat("a", 64)}}
	arguments, err := BuildServeArguments(configuration, "/private/vllm.sock")
	if err != nil {
		t.Fatal(err)
	}
	expectedPrefix := []string{"-I", "-m", "vllm.entrypoints.cli.main", "serve", "/models/snapshot", "--uds", "/private/vllm.sock", "--api-server-count", "1"}
	if len(arguments) < len(expectedPrefix) || !slices.Equal(arguments[:len(expectedPrefix)], expectedPrefix) {
		t.Fatalf("serve command prefix = %q, want %q", arguments, expectedPrefix)
	}
	if slices.Contains(arguments, "vllm.entrypoints.openai.api_server") || slices.Contains(arguments, "--model") {
		t.Fatalf("deprecated api_server launch shape remains: %q", arguments)
	}
}

func TestSmokeServerArgumentsLaunchVLLMServeSubcommand(t *testing.T) {
	arguments := smokeServerArguments("/router-smoke/vllm.sock", "/smoke-model")
	expectedPrefix := []string{"-I", "-m", "vllm.entrypoints.cli.main", "serve", "/smoke-model", "--uds", "/router-smoke/vllm.sock"}
	if !slices.Equal(arguments[:len(expectedPrefix)], expectedPrefix) {
		t.Fatalf("smoke command prefix = %q, want %q", arguments, expectedPrefix)
	}
}

func TestBuildServeArgumentsRejectsOptionShapedSnapshotPath(t *testing.T) {
	configuration := VLLMModelConfig{Snapshot: SnapshotIdentity{Path: "--config=/other/config.yaml", TreeDigest: strings.Repeat("a", 64)}}
	if arguments, err := BuildServeArguments(configuration, "/private/vllm.sock"); err == nil {
		t.Fatalf("option-shaped positional model was accepted: %q", arguments)
	}
}

func TestServeArgumentsAcceptCompleteOptionsSharingRouterOwnedPrefix(t *testing.T) {
	accepted := [][]string{
		{"--reasoning-parser", "deepseek_r1"},
		{"--reasoning_parser=qwen3"},
		{"--load-format", "safetensors"},
		{"--load-format=gguf"},
		{"--speculative-config.method", "ngram"},
		{"--headless-client-handshake-address", "127.0.0.1:5000"},
		{"--checkpoint-prepare-on-startup"},
		{"--sleep-mode-backend", "cuda"},
		{"--reasoning-effort-map", `{"low":256}`},
		{"--cache-aware-admission-window", "8"},
		{"--cache-aware-admission-threshold", "0.5"},
		{"--max-num-inflight-kv-loads", "4"},
		{"--monokernel"},
		{"--shuffle-safetensors-files"},
		{"--watchdog-config", `{"timeout":60}`},
	}
	for _, arguments := range accepted {
		if err := ValidateServeArguments(arguments); err != nil {
			t.Errorf("serve arguments %q rejected: %v", arguments, err)
		}
	}
}

func TestServeArgumentsRejectRouterOwnedOptionsInEveryParserForm(t *testing.T) {
	rejected := []string{
		"--trust-remote",
		"--ud=/other.sock",
		"--api-k=secret",
		"--hf-overrides.architectures=[\"Other\"]",
		"--model-loader-extra-config.path=/other",
		"--api-server-count=4",
		"--omni",
		"--grpc",
		"--reasoning-parser-plugin=bad.module",
		"--",
	}
	for _, argument := range rejected {
		if err := ValidateServeArguments([]string{argument}); err == nil {
			t.Errorf("router-owned serve argument %q accepted", argument)
		}
	}
}

func TestSettingsServeArgumentsUseBooleanFlagFormsForChunkedPrefill(t *testing.T) {
	enabled, disabled := true, false
	tests := []struct {
		name  string
		value *bool
		want  []string
	}{
		{"enabled", &enabled, []string{"--enable-chunked-prefill"}},
		{"disabled", &disabled, []string{"--no-enable-chunked-prefill"}},
		{"unset", nil, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			arguments := settingsServeArguments(CommonSettings{EnableChunkedPrefill: test.value})
			if !slices.Equal(arguments, test.want) {
				t.Fatalf("chunked prefill arguments = %q, want %q", arguments, test.want)
			}
			for _, argument := range arguments {
				if strings.HasPrefix(argument, "--enable-chunked-prefill=") {
					t.Fatalf("value-carrying chunked prefill flag emitted: %q", arguments)
				}
			}
		})
	}
}

func TestBuildServeArgumentsMapsTranscriptionRunnerToGenerate(t *testing.T) {
	configuration := VLLMModelConfig{Snapshot: SnapshotIdentity{Path: "/models/snapshot", TreeDigest: strings.Repeat("a", 64)}, Runner: "transcription"}
	arguments, err := BuildServeArguments(configuration, "/private/vllm.sock")
	if err != nil {
		t.Fatal(err)
	}
	if !containsAdjacentArguments(arguments, "--runner", "generate") {
		t.Fatalf("transcription runner did not launch the generate runner: %q", arguments)
	}
	if containsAdjacentArguments(arguments, "--runner", "transcription") {
		t.Fatalf("unsupported upstream runner value emitted: %q", arguments)
	}
	if slices.Contains(arguments, "--task") {
		t.Fatalf("legacy task flag emitted beside a runner: %q", arguments)
	}
}

func TestSettingsServeArgumentsEmitExtensibleKVCacheFlagForms(t *testing.T) {
	enabled, disabled := true, false
	tests := []struct {
		name  string
		value *bool
		want  []string
	}{
		{"enabled", &enabled, []string{"--enable-extensible-kv-cache"}},
		{"disabled", &disabled, []string{"--no-enable-extensible-kv-cache"}},
		{"unset", nil, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			arguments := settingsServeArguments(CommonSettings{EnableExtensibleKVCache: test.value})
			if !slices.Equal(arguments, test.want) {
				t.Fatalf("extensible KV cache arguments = %q, want %q", arguments, test.want)
			}
		})
	}
}

func TestParseModelConfigReadsExtensibleKVCacheSetting(t *testing.T) {
	configuration, err := ParseModelConfig([]byte(modelConfigWithSettings(`{"enable_extensible_kv_cache":false}`)))
	if err != nil {
		t.Fatal(err)
	}
	if configuration.Settings.EnableExtensibleKVCache == nil || *configuration.Settings.EnableExtensibleKVCache {
		t.Fatalf("extensible KV cache setting = %v, want false", configuration.Settings.EnableExtensibleKVCache)
	}
	if _, err := ParseModelConfig([]byte(modelConfigWithSettings(`{"enable_extensible_kv_cache":"false"}`))); err == nil {
		t.Fatal("string extensible KV cache setting was accepted")
	}
}

func modelConfigWithSettings(settings string) string {
	return `{"backend_mode":"vllm","vllm":{"snapshot":{"path":"/models/snapshot","tree_digest":"` + strings.Repeat("a", 64) + `"},"settings":` + settings + `}}`
}

func containsAdjacentArguments(arguments []string, flag string, value string) bool {
	for index := 0; index+1 < len(arguments); index++ {
		if arguments[index] == flag && arguments[index+1] == value {
			return true
		}
	}
	return false
}
