package catalog

import "testing"

func TestOnlyKoboldReadsOllamaSamplersAtTopLevel(t *testing.T) {
	for family, wantTopLevel := range map[string]bool{"kobold": true, "llama_sdcpp": false} {
		config := `{"backend_mode":"` + family + `","model_param":"/models/qwen.gguf","gendefaults":{"temperature":0.2}}`

		defaults := profileFor(t, config, sharingPolicy).GenerationDefaults()

		if defaults.OllamaReadsTopLevel != wantTopLevel {
			t.Fatalf("%s: OllamaReadsTopLevel = %v, want %v", family, defaults.OllamaReadsTopLevel, wantTopLevel)
		}
	}
}
