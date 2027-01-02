package vllmconversion

import (
	"encoding/json"
	"slices"
	"strconv"

	"tensors-router/internal/catalog"
)

const (
	generationOverrideOption = "--override-generation-config"
	noteSamplingMoved        = "The same values, now set as vLLM defaults. Clients can still override them."
	noteSamplerMissing       = "vLLM has no such sampling setting."
)

var vllmNameForSampler = map[string]string{
	"temperature":       "temperature",
	"top_k":             "top_k",
	"top_p":             "top_p",
	"min_p":             "min_p",
	"presence_penalty":  "presence_penalty",
	"frequency_penalty": "frequency_penalty",
	"repeat_penalty":    "repetition_penalty",
}

func (conversion *conversion) convertSampling() {
	defaults := catalog.ConfiguredSamplerDefaults(conversion.source.values[catalog.GenerationDefaultsKey])
	moved := map[string]json.Number{}
	names := make([]string, 0, len(defaults))
	for name := range defaults {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		value := defaults[name]
		vllmName, supported := vllmNameForSampler[name]
		if number, err := strconv.ParseFloat(string(value), 64); supported && err == nil {
			moved[vllmName] = json.Number(strconv.FormatFloat(number, 'g', -1, 64))
			continue
		}
		conversion.add(Line{Field: catalog.GenerationDefaultsKey + "." + name, Group: GroupLost, Old: shownValue(name, value), Note: noteSamplerMissing})
	}
	if len(moved) > 0 {
		encoded, _ := json.Marshal(moved)
		conversion.model.ServeArgs = append(conversion.model.ServeArgs, generationOverrideOption, string(encoded))
		conversion.add(Line{Field: catalog.GenerationDefaultsKey, Group: GroupChanged, New: string(encoded), Note: noteSamplingMoved})
	}
	if len(defaults) == 0 && !isEmptyValue(conversion.source.values[catalog.GenerationDefaultsKey]) {
		conversion.add(Line{Field: catalog.GenerationDefaultsKey, Group: GroupLost, Note: "The value cannot be read, so the old config did not use it either."})
	}
	if len(defaults) == 0 && conversion.target.HasGenerationConfig {
		conversion.add(Line{Field: "sampling_defaults", Group: GroupChanged, Note: "The old config sets none. vLLM uses the values the model recommends in generation_config.json, so answers can differ."})
	}
	if !isEmptyValue(conversion.source.values[catalog.GenerationDefaultsOverwriteKey]) {
		conversion.add(Line{Field: catalog.GenerationDefaultsOverwriteKey, Group: GroupLost, Note: "vLLM only has defaults. What a client sends always wins."})
	}
}
