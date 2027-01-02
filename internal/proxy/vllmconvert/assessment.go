package vllmconvert

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"runtime"

	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmconversion"
	"tensors-router/internal/vllmmodelfiles"
)

const (
	memoryForWeightsFactor = 1.2
	memoryForRuntimeMB     = 4096
	usableShareOfFree      = 0.9
	smallestMemoryShare    = 0.05
	shareOfUnknownMemory   = 0.5
)

type node struct {
	device    vllm.Device
	state     vllm.State
	loadsGGUF bool
}

type assessment struct {
	request siteapi.VLLMConversionRequest
	node    node
	config  ConfigFile
	source  vllmconversion.Source
	digest  string

	file         modelFile
	draft        *vllmmodelfiles.Draft
	draftFiles   []vllmmodelfiles.File
	facts        vllmmodelfiles.Facts
	download     *siteapi.VLLMConversionDownload
	incompatible []vllmconversion.Problem
	blockers     []vllmconversion.Problem
	warnings     []string
	memoryShare  float64
	result       vllmconversion.Result
}

func (component *Component) readyNode(ctx context.Context) (node, error) {
	if component.options.VLLM == nil {
		return node{}, errNoVLLM
	}
	state := component.options.VLLM.State(ctx)
	if state.LifecycleState != vllm.LifecycleReady {
		return node{}, conflict("vllm_not_ready", "vLLM is not installed and ready on this node")
	}
	kind := state.InstallDevice
	if kind == "" {
		kind = state.SelectedProfile
	}
	return node{device: vllm.Device{Kind: kind, Architecture: runtime.GOARCH}, state: state, loadsGGUF: state.GGUFPluginVersion != ""}, nil
}

func (component *Component) assess(ctx context.Context, request siteapi.VLLMConversionRequest) (*assessment, error) {
	node, err := component.readyNode(ctx)
	if err != nil {
		return nil, err
	}
	if request.MemoryShare < 0 || request.MemoryShare > 1 {
		return nil, invalid("the share of the system memory must be between 0 and 1")
	}
	config, err := component.deps.ReadConfig(request.Config)
	if err != nil {
		return nil, err
	}
	source, err := vllmconversion.ParseSource(config.Content, component.deps.DefaultBackendMode())
	if err != nil {
		return nil, invalid("%v", err)
	}
	if !source.Convertible() {
		return nil, invalid("%q is already a vLLM config", config.ID)
	}
	if source.TextModelPath() == "" && !source.ModelIsUnresolved() {
		return nil, invalid("%q has no text model", config.ID)
	}
	digest := sha256.Sum256(config.Content)
	assessed := &assessment{request: request, node: node, config: config, source: source, digest: hex.EncodeToString(digest[:]), file: inspectModelFile(source)}
	if request.Repository != "" {
		err = component.assessDownload(ctx, assessed)
	} else {
		err = component.assessExistingFile(assessed)
	}
	if err != nil {
		return nil, err
	}
	assessed.memoryShare = component.memoryShare(ctx, assessed)
	return assessed, assessed.convert()
}

func (assessed *assessment) downloads() bool {
	return assessed.request.Repository != ""
}

func (assessed *assessment) convert() error {
	result, err := vllmconversion.Convert(assessed.source, assessed.target(vllm.SnapshotIdentity{}, nil))
	assessed.result = result
	return err
}

func (assessed *assessment) target(snapshot vllm.SnapshotIdentity, weights *vllm.GGUFWeights) vllmconversion.Target {
	if assessed.downloads() {
		snapshot.Repository, snapshot.Revision = assessed.download.Repository, assessed.download.Commit
	} else if weights == nil {
		weights = &vllm.GGUFWeights{}
	}
	return vllmconversion.Target{
		Snapshot:               snapshot,
		GGUF:                   weights,
		AllowIncompatibleModel: !assessed.downloads() && assessed.request.AllowIncompatible && assessed.hasProblemOf(vllmconversion.ProblemOfModel),
		ContextLimit:           assessed.facts.ContextLimit,
		LayerCount:             int(assessed.file.metadata.BlockCount),
		SeesImages:             assessed.facts.SeesImages,
		HasGenerationConfig:    assessed.facts.HasGenerationConfig,
		MemoryShare:            assessed.memoryShare,
		RunsOnCPU:              assessed.node.device.Kind == vllm.DeviceCPU,
	}
}

func (assessed *assessment) hasProblemOf(kind string) bool {
	for _, problem := range assessed.incompatible {
		if problem.Kind == kind {
			return true
		}
	}
	return false
}

func (component *Component) memoryShare(ctx context.Context, assessed *assessment) float64 {
	if assessed.node.device.Kind != vllm.DeviceCPU || !assessed.downloads() {
		return 0
	}
	if assessed.request.MemoryShare > 0 {
		return assessed.request.MemoryShare
	}
	memory, known := component.deps.SystemMemory(ctx)
	if !known || memory.TotalMB <= 0 {
		return shareOfUnknownMemory
	}
	return suggestedMemoryShare(assessed.download.WeightBytes, memory)
}

func suggestedMemoryShare(weightBytes int64, memory SystemMemory) float64 {
	total := float64(memory.TotalMB)
	needed := float64(weightBytes)/(1<<20)*memoryForWeightsFactor + memoryForRuntimeMB
	share := min(needed, float64(memory.FreeMB)*usableShareOfFree) / total
	return max(math.Floor(share*100)/100, smallestMemoryShare)
}
