package vllmconvert

import (
	"path/filepath"
	"regexp"
	"strings"

	"tensors-router/internal/gguf"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmconversion"
)

type modelFile struct {
	path            string
	sizeBytes       int64
	metadata        gguf.Metadata
	blockers        []vllmconversion.Problem
	projectorNearby bool
}

var partOfSplitModel = regexp.MustCompile(`(?i)-\d{5}-of-\d{5}\.gguf$`)

func inspectModelFile(source vllmconversion.Source) modelFile {
	configured := source.TextModelPath()
	if source.ModelIsUnresolved() {
		return modelFile{path: configured, blockers: blocked("model_unresolved", "The model file of this config is not on this node yet.")}
	}
	resolved, err := filepath.EvalSymlinks(configured)
	if err == nil {
		resolved, err = filepath.Abs(resolved)
	}
	if err != nil {
		return modelFile{path: configured, blockers: blocked("model_not_found", "The model file of this config was not found.")}
	}
	if source.NamesSeveralModelFiles() || partOfSplitModel.MatchString(resolved) {
		return modelFile{path: resolved, blockers: blocked("split_gguf", "This GGUF file is split into several parts. Merge them into one file first.")}
	}
	model, err := gguf.ReadModelFile(resolved)
	if err != nil || !strings.EqualFold(filepath.Ext(resolved), ".gguf") {
		return modelFile{path: resolved, blockers: blocked("not_gguf", "The model file of this config is not a readable GGUF file.")}
	}
	projectors, _ := filepath.Glob(filepath.Join(escapedForGlob(filepath.Dir(resolved)), "*mmproj*.gguf"))
	return modelFile{path: resolved, sizeBytes: model.FileBytes, metadata: model.Metadata, projectorNearby: len(projectors) > 0}
}

func escapedForGlob(folder string) string {
	return regexp.MustCompile(`[*?\[]`).ReplaceAllString(folder, "[$0]")
}

func blocked(code string, message string) []vllmconversion.Problem {
	return []vllmconversion.Problem{{Code: code, Message: message}}
}

func (component *Component) assessExistingFile(assessed *assessment) error {
	assessed.blockers = append(assessed.blockers, assessed.file.blockers...)
	if len(assessed.file.blockers) > 0 {
		return nil
	}
	assessed.incompatible = append(assessed.node.problemsWithGGUF(), problemsOfModel(vllm.GGUFArchitectureIncompatibilities(assessed.file.metadata.Architecture))...)
	if assessed.file.projectorNearby {
		assessed.warnings = append(assessed.warnings, "An mmproj file lies next to the GGUF file. The GGUF plugin may load it too, although the new config is for text only.")
	}
	if assessed.request.DraftID == "" {
		return nil
	}
	return component.assessDraft(assessed)
}

func (component *Component) assessDraft(assessed *assessment) error {
	draft, err := component.draft(assessed.request.DraftID)
	if err != nil {
		return err
	}
	files, err := draft.Files()
	if err != nil {
		return err
	}
	assessed.draft, assessed.draftFiles = draft, files
	missing, err := draft.MissingParts()
	if err != nil {
		return err
	}
	for _, name := range missing {
		assessed.blockers = append(assessed.blockers, vllmconversion.Problem{Code: "file_missing", Message: name + " is missing."})
	}
	if len(missing) > 0 {
		return nil
	}
	facts, err := draft.Facts()
	if err != nil {
		assessed.blockers = append(assessed.blockers, vllmconversion.Problem{Code: "config_unreadable", Message: err.Error()})
		return nil
	}
	assessed.facts = facts
	reasons, err := vllm.GGUFIncompatibilities(assessed.file.path, draft.Folder())
	if err != nil {
		assessed.blockers = append(assessed.blockers, vllmconversion.Problem{Code: "config_unreadable", Message: err.Error()})
		return nil
	}
	assessed.incompatible = append(assessed.node.problemsWithGGUF(), problemsOfModel(reasons)...)
	if difference := facts.DifferenceTo(assessed.file.metadata); difference != "" {
		assessed.incompatible = append(assessed.incompatible, vllmconversion.Problem{Code: "model_files_mismatch", Kind: vllmconversion.ProblemOfSettings, Message: vllmconversion.IncompatiblePrefix + difference})
	}
	if !facts.HasChatTemplate {
		assessed.warnings = append(assessed.warnings, noChatTemplate)
	}
	return nil
}

const noChatTemplate = "The files contain no chat template, so chat requests may fail."

func problemsOfModel(reasons []vllm.ModelIncompatibility) []vllmconversion.Problem {
	problems := make([]vllmconversion.Problem, 0, len(reasons))
	for _, reason := range reasons {
		problems = append(problems, vllmconversion.Problem{Code: reason.Code, Kind: vllmconversion.ProblemOfModel, Message: reason.Message})
	}
	return problems
}

func (node node) problemsWithGGUF() []vllmconversion.Problem {
	problem := func(code string, message string) []vllmconversion.Problem {
		return []vllmconversion.Problem{{Code: code, Kind: vllmconversion.ProblemOfNode, Message: vllmconversion.IncompatiblePrefix + message}}
	}
	switch {
	case node.device.Kind == vllm.DeviceCPU || node.device.Kind == vllm.DeviceROCm:
		return problem("needs_nvidia", "GGUF files need vLLM for NVIDIA. This node has vLLM for "+node.device.Label()+", so it cannot load the new config")
	case !node.loadsGGUF && node.state.GGUFPluginError != "":
		return problem("no_gguf_support", "the GGUF plugin could not be added to vLLM on this node: "+node.state.GGUFPluginError)
	case !node.loadsGGUF:
		return problem("no_gguf_support", "vLLM on this node was installed without GGUF support. Install it again for NVIDIA to load the new config")
	case node.state.InstallDeviceMissing || node.state.InstallDeviceUnusable:
		return problem("gpu_not_usable", "vLLM on this node cannot use an NVIDIA GPU at the moment")
	default:
		return nil
	}
}
