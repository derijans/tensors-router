package vllm

import (
	"slices"
	"testing"
)

func TestDecisionStrategiesMirrorUpstreamReadStrategies(t *testing.T) {
	want := []string{"next-token", "liquid", "diffusion-canvas", "joint-schema", "clef-flash", "d3"}
	if got := DecisionStrategies(); !slices.Equal(got, want) {
		t.Fatalf("strategies=%v, want %v", got, want)
	}
}

func TestDecisionReadoutForArchitectureMapsServedArchitectures(t *testing.T) {
	cases := map[string]DecisionReadout{
		"Qwen3ForCausalLM":                      {Strategy: "next-token", Family: TaskFamilyGeneration},
		"Qwen3_5ForConditionalGeneration":       {Strategy: "next-token", Family: TaskFamilyGeneration},
		"Qwen3_5MoeForConditionalGeneration":    {Strategy: "next-token", Family: TaskFamilyGeneration},
		"Gemma4ForCausalLM":                     {Strategy: "next-token", Family: TaskFamilyGeneration},
		"Gemma4ForConditionalGeneration":        {Strategy: "next-token", Family: TaskFamilyGeneration},
		"Gemma4UnifiedForConditionalGeneration": {Strategy: "next-token", Family: TaskFamilyGeneration},
		"Lfm2VlForConditionalGeneration":        {Strategy: "liquid", Family: TaskFamilyGeneration},
		"DiffusionGemmaForBlockDiffusion":       {Strategy: "diffusion-canvas", Family: TaskFamilyGeneration},
		"ClefOmniForJointSchema":                {Strategy: "joint-schema", Family: TaskFamilyPooling},
		"ClefFlashForJointSchema":               {Strategy: "clef-flash", Family: TaskFamilyPooling},
		DecisionThreeArchitecture:               {Strategy: "d3", Family: TaskFamilyPooling},
	}
	for architecture, want := range cases {
		if got, found := DecisionReadoutForArchitecture(architecture); !found || got != want {
			t.Fatalf("%s: readout=%#v found=%v, want %#v", architecture, got, found, want)
		}
	}
}

func TestDecisionReadoutForArchitectureIgnoresUnservedArchitectures(t *testing.T) {
	for _, architecture := range []string{"ValenQwenForDecisionMaking", "Qwen3_5ForCausalLM", "OpenJevForDecision", "Qwen3_5Model", "Qwen3_5ForSlotDecision", ""} {
		if readout, found := DecisionReadoutForArchitecture(architecture); found {
			t.Fatalf("%q resolved to %#v", architecture, readout)
		}
	}
}

func TestDecisionReadoutForStrategyAcceptsOnlyKnownIDs(t *testing.T) {
	if readout, found := DecisionReadoutForStrategy("d3"); !found || readout.Family != TaskFamilyPooling {
		t.Fatalf("d3 readout=%#v found=%v", readout, found)
	}
	for _, unknown := range []string{"slot-lm", "D3", "clef", ""} {
		if readout, found := DecisionReadoutForStrategy(unknown); found {
			t.Fatalf("%q resolved to %#v", unknown, readout)
		}
	}
}

func TestDecisionReadoutServableRequiresMatchingTaskFamily(t *testing.T) {
	nextToken, _ := DecisionReadoutForStrategy("next-token")
	decisionThree, _ := DecisionReadoutForStrategy("d3")
	clefFlash, _ := DecisionReadoutForStrategy("clef-flash")
	if !nextToken.ServableBy("generate", nil) || !decisionThree.ServableBy("classify", nil) || !clefFlash.ServableBy("token_classify", nil) {
		t.Fatal("a readout was refused on its own task family")
	}
	if nextToken.ServableBy("embed", nil) || decisionThree.ServableBy("generate", nil) || clefFlash.ServableBy("transcription", nil) {
		t.Fatal("a readout was accepted on a foreign task family")
	}
}

func TestNextTokenReadoutNeedsLogprobsMode(t *testing.T) {
	nextToken, _ := DecisionReadoutForStrategy("next-token")
	liquid, _ := DecisionReadoutForStrategy("liquid")
	logitArguments := [][]string{
		{"--logprobs-mode", "raw_logits"},
		{"--logprobs-mode=processed_logits"},
		{"--logprobs_mode", "processed_logits"},
		{"--logprobs", "raw_logits"},
		{"--logprobs-mode", "processed_logprobs", "--logprobs-mode", "raw_logits"},
	}
	for _, arguments := range logitArguments {
		if nextToken.ServableBy("generate", arguments) {
			t.Fatalf("next-token readout served with %v", arguments)
		}
		if !liquid.ServableBy("generate", arguments) {
			t.Fatalf("liquid readout refused with %v", arguments)
		}
	}
	logprobArguments := [][]string{
		{"--logprobs-mode", "processed_logprobs"},
		{"--logprobs-mode=raw_logprobs"},
		{"--logprobs-mode", "raw_logits", "--logprobs-mode", "raw_logprobs"},
		{"--max-logprobs", "20"},
	}
	for _, arguments := range logprobArguments {
		if !nextToken.ServableBy("generate", arguments) {
			t.Fatalf("next-token readout refused with %v", arguments)
		}
	}
}
