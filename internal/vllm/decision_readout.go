package vllm

import (
	"slices"
	"strings"
)

type DecisionReadout struct {
	Strategy string
	Family   TaskFamily
}

const (
	nextTokenStrategy           = "next-token"
	logprobsModeOption          = "--logprobs-mode"
	shortestLogprobsModeOption  = "--logp"
	rawLogitsLogprobsMode       = "raw_logits"
	processedLogitsLogprobsMode = "processed_logits"
)

var decisionReadouts = []DecisionReadout{
	{Strategy: nextTokenStrategy, Family: TaskFamilyGeneration},
	{Strategy: "liquid", Family: TaskFamilyGeneration},
	{Strategy: "diffusion-canvas", Family: TaskFamilyGeneration},
	{Strategy: "joint-schema", Family: TaskFamilyPooling},
	{Strategy: "clef-flash", Family: TaskFamilyPooling},
	{Strategy: "d3", Family: TaskFamilyPooling},
}

var decisionStrategyByArchitecture = map[string]string{
	"Qwen3ForCausalLM":                      nextTokenStrategy,
	"Qwen3_5ForConditionalGeneration":       nextTokenStrategy,
	"Qwen3_5MoeForConditionalGeneration":    nextTokenStrategy,
	"Gemma4ForCausalLM":                     nextTokenStrategy,
	"Gemma4ForConditionalGeneration":        nextTokenStrategy,
	"Gemma4UnifiedForConditionalGeneration": nextTokenStrategy,
	"Lfm2VlForConditionalGeneration":        "liquid",
	"DiffusionGemmaForBlockDiffusion":       "diffusion-canvas",
	"ClefOmniForJointSchema":                "joint-schema",
	"ClefFlashForJointSchema":               "clef-flash",
	DecisionThreeArchitecture:               "d3",
}

func DecisionStrategies() []string {
	strategies := make([]string, 0, len(decisionReadouts))
	for _, readout := range decisionReadouts {
		strategies = append(strategies, readout.Strategy)
	}
	return strategies
}

func DecisionReadoutForStrategy(strategy string) (DecisionReadout, bool) {
	index := slices.IndexFunc(decisionReadouts, func(readout DecisionReadout) bool { return readout.Strategy == strategy })
	if index < 0 {
		return DecisionReadout{}, false
	}
	return decisionReadouts[index], true
}

func DecisionReadoutForArchitecture(architecture string) (DecisionReadout, bool) {
	strategy, found := decisionStrategyByArchitecture[architecture]
	if !found {
		return DecisionReadout{}, false
	}
	return DecisionReadoutForStrategy(strategy)
}

func (readout DecisionReadout) ServableBy(task string, serveArguments []string) bool {
	if ClassifyTask(task) != readout.Family {
		return false
	}
	return readout.Strategy != nextTokenStrategy || !logprobsModeReturnsLogits(serveArguments)
}

func logprobsModeReturnsLogits(serveArguments []string) bool {
	switch configuredLogprobsMode(serveArguments) {
	case rawLogitsLogprobsMode, processedLogitsLogprobsMode:
		return true
	default:
		return false
	}
}

func configuredLogprobsMode(serveArguments []string) string {
	mode := ""
	for index, argument := range serveArguments {
		if !namesLogprobsModeOption(serveOptionName(argument)) {
			continue
		}
		if _, inlineValue, hasInlineValue := strings.Cut(argument, "="); hasInlineValue {
			mode = inlineValue
		} else if index+1 < len(serveArguments) {
			mode = serveArguments[index+1]
		}
	}
	return strings.ToLower(strings.TrimSpace(mode))
}

func namesLogprobsModeOption(name string) bool {
	return strings.HasPrefix(name, shortestLogprobsModeOption) && strings.HasPrefix(logprobsModeOption, name)
}
