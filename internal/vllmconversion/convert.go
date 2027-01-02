package vllmconversion

import (
	"encoding/json"
	"fmt"

	"tensors-router/internal/backendmode"
	"tensors-router/internal/catalog"
	"tensors-router/internal/idleunload"
	"tensors-router/internal/unloadpolicy"
	"tensors-router/internal/vllm"
)

type Target struct {
	Snapshot               vllm.SnapshotIdentity
	GGUF                   *vllm.GGUFWeights
	AllowIncompatibleModel bool
	ContextLimit           int
	LayerCount             int
	SeesImages             bool
	HasGenerationConfig    bool
	MemoryShare            float64
	RunsOnCPU              bool
}

type Result struct {
	Config map[string]json.RawMessage
	Report Report
}

type conversion struct {
	source Source
	target Target
	model  vllm.VLLMModelConfig
	config map[string]json.RawMessage
	report Report
}

func Convert(source Source, target Target) (Result, error) {
	conversion := &conversion{source: source, target: target, config: map[string]json.RawMessage{}}
	conversion.model = vllm.VLLMModelConfig{
		Snapshot: target.Snapshot, GGUF: target.GGUF, AllowIncompatibleModel: target.AllowIncompatibleModel,
		Runner: "generate", Task: "generate",
	}
	conversion.convertBackend()
	conversion.convertModel()
	conversion.convertImages()
	conversion.convertContext()
	conversion.convertMemory()
	conversion.convertSampling()
	conversion.keepRouterFields()
	conversion.explainServingDifferences()
	conversion.explainRemainingFields()
	section, err := json.Marshal(conversion.model)
	if err != nil {
		return Result{}, fmt.Errorf("write the vllm section: %w", err)
	}
	conversion.config[vllm.BackendID] = section
	return Result{Config: conversion.config, Report: conversion.report}, nil
}

func (conversion *conversion) add(line Line) {
	line.Field = conversion.source.nameInConfig(line.Field)
	conversion.report = append(conversion.report, line)
}

func (conversion *conversion) convertBackend() {
	conversion.config[backendmode.Key], _ = json.Marshal(backendmode.VLLM)
	conversion.add(Line{Field: backendmode.Key, Group: GroupChanged, Old: conversion.source.BackendMode, New: backendmode.VLLM})
}

func (conversion *conversion) convertModel() {
	line := Line{Field: conversion.source.textModelField(), Group: GroupKept, Old: conversion.source.TextModelPath(), Note: "The same file. It is not changed."}
	if conversion.target.GGUF == nil {
		line.Group, line.New, line.Note = GroupChanged, conversion.target.Snapshot.Repository, "The downloaded model. The old file is not changed."
	}
	conversion.add(line)
	if line.Field == "model_param" && !isEmptyValue(conversion.source.values["model"]) {
		conversion.add(Line{Field: "model", Group: GroupUnneeded, Note: "The old config uses model_param instead."})
	}
}

func (conversion *conversion) convertImages() {
	projector := conversion.source.projector()
	switch {
	case projector == "":
	case conversion.target.GGUF == nil && conversion.target.SeesImages:
		conversion.model.Task = "multimodal"
		conversion.add(Line{Field: "mmproj", Group: GroupChanged, Old: projector, Note: "Images work. This part is included in the downloaded model."})
	case conversion.target.GGUF == nil:
		conversion.add(Line{Field: "mmproj", Group: GroupLost, Old: projector, Note: "The downloaded model cannot see images.", NeedsConfirmation: true})
	default:
		conversion.add(Line{Field: "mmproj", Group: GroupLost, Old: projector, Note: "With a GGUF file vLLM handles text only. Requests with images fail.", NeedsConfirmation: true})
	}
}

func (conversion *conversion) convertContext() {
	wanted, limit := conversion.source.number("contextsize"), conversion.target.ContextLimit
	switch {
	case wanted <= 0:
		note := "The old config sets none. vLLM uses the maximum of the model, which can need a lot of memory."
		conversion.add(Line{Field: "contextsize", Group: GroupChanged, New: numberOrEmpty(limit), Note: note})
		return
	case limit > 0 && wanted > limit:
		conversion.model.Settings.MaxModelLength = limit
		conversion.add(Line{Field: "contextsize", Group: GroupChanged, Old: fmt.Sprint(wanted), New: fmt.Sprint(limit), Note: "Lowered to the maximum of the model. vLLM does not start with more."})
	default:
		conversion.model.Settings.MaxModelLength = wanted
		conversion.add(Line{Field: "contextsize", Group: GroupKept, Old: fmt.Sprint(wanted), New: fmt.Sprint(wanted), Note: conversion.sharedContextNote()})
	}
}

func (conversion *conversion) sharedContextNote() string {
	if slots := conversion.source.number("parallel"); slots > 1 {
		return fmt.Sprintf("In vLLM each request can use all of it. llama.cpp may have divided it among %d slots.", slots)
	}
	return ""
}

func (conversion *conversion) convertMemory() {
	if conversion.target.MemoryShare > 0 {
		conversion.model.Settings.GPUUtilization = conversion.target.MemoryShare
		conversion.add(Line{Field: "memory", Group: GroupChanged, New: fmt.Sprint(conversion.target.MemoryShare), Note: "The share of the system memory that vLLM may use. Without a limit it reserves nearly all of it."})
		return
	}
	note := "vLLM uses nearly the whole GPU. Set gpu_memory_utilization if other programs need it too."
	if conversion.target.RunsOnCPU {
		note = "vLLM reserves nearly all of the system memory. Set gpu_memory_utilization to limit it."
	}
	conversion.add(Line{Field: "memory", Group: GroupChanged, Note: note})
}

func (conversion *conversion) keepRouterFields() {
	notes := map[string]string{
		catalog.JinjaKwargsKey:                 "",
		catalog.RouterJinjaKwargsPrecedenceKey: "",
		idleunload.Key:                         "",
		unloadpolicy.Key:                       "It only unloads other vLLM models.",
	}
	for _, field := range conversion.source.fieldsWithValues() {
		note, kept := notes[field]
		if !kept {
			continue
		}
		value := conversion.source.values[field]
		conversion.config[field] = value
		conversion.add(Line{Field: field, Group: GroupKept, Old: shownValue(field, value), New: shownValue(field, value), Note: note})
	}
}

func (conversion *conversion) explainServingDifferences() {
	conversion.add(Line{Field: "tool_calls", Group: GroupLost, Note: noteToolCalls})
	conversion.add(Line{Field: "thinking_text", Group: GroupChanged, Note: "The thoughts of a thinking model can appear in the answer. --reasoning-parser in serve_args separates them."})
	if conversion.source.BackendMode == backendmode.Kobold {
		conversion.add(Line{Field: "koboldcpp_api", Group: GroupLost, Note: "KoboldCpp's own API, /api/v1 and /api/extra, does not exist in vLLM."})
	}
	conversion.explainGPULayers()
}

func (conversion *conversion) explainGPULayers() {
	layers, all := conversion.source.number("gpulayers"), conversion.target.LayerCount
	switch {
	case layers == 0:
	case layers > 0 && all > 0 && layers < all:
		conversion.add(Line{Field: "gpulayers", Group: GroupLost, Old: fmt.Sprint(layers), Note: fmt.Sprintf("Only %d of %d layers were on the GPU. %s", layers, all, noteNoCPUOffload)})
	default:
		conversion.add(Line{Field: "gpulayers", Group: GroupUnneeded, Old: fmt.Sprint(layers), Note: noteAutomatic})
	}
}

func (conversion *conversion) explainRemainingFields() {
	for _, field := range conversion.source.fieldsWithValues() {
		rule, known := ruleFor(field)
		needed, missesNeededField := conversion.source.missingFieldFor(field)
		switch {
		case !known:
			conversion.add(Line{Field: field, Group: GroupLost, Note: "The router does not know this field."})
		case rule.handledElsewhere():
		case missesNeededField:
			conversion.add(Line{Field: field, Group: GroupUnneeded, Note: fmt.Sprintf(noteUnusedOption, needed)})
		case conversion.source.hasUsualValue(field):
			conversion.add(Line{Field: field, Group: GroupUnneeded, Old: shownValue(field, conversion.source.values[field]), Note: noteDefaultValue})
		default:
			conversion.add(Line{Field: field, Group: rule.group, Old: shownValue(field, conversion.source.values[field]), Note: rule.note, NeedsConfirmation: rule.confirm})
		}
	}
}

func numberOrEmpty(value int) string {
	if value <= 0 {
		return ""
	}
	return fmt.Sprint(value)
}

func WithDownloadedSnapshot(config map[string]json.RawMessage, snapshot vllm.SnapshotIdentity) (map[string]json.RawMessage, error) {
	var model vllm.VLLMModelConfig
	if err := json.Unmarshal(config[vllm.BackendID], &model); err != nil {
		return nil, fmt.Errorf("read the prepared vllm section: %w", err)
	}
	model.Snapshot = snapshot
	section, err := json.Marshal(model)
	if err != nil {
		return nil, err
	}
	completed := make(map[string]json.RawMessage, len(config))
	for field, value := range config {
		completed[field] = value
	}
	completed[vllm.BackendID] = section
	return completed, nil
}
