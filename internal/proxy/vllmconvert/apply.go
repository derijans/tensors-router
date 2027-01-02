package vllmconvert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmconversion"
)

func (component *Component) apply(ctx context.Context, request siteapi.VLLMConversionRequest) (any, error) {
	assessed, err := component.assess(ctx, request)
	if err != nil {
		return nil, err
	}
	name, err := component.nameFor(assessed)
	if err != nil {
		return nil, err
	}
	if err := assessed.mayBeWritten(); err != nil {
		return nil, err
	}
	if assessed.downloads() {
		waiting, err := component.waiting.start(assessed, name)
		if err != nil {
			return nil, err
		}
		return siteapi.VLLMConversionResult{NodeID: component.deps.NodeID(), Name: name, Waiting: &waiting}, nil
	}
	if err := component.writeForExistingFile(assessed, name); err != nil {
		return nil, err
	}
	component.logger.Printf("vLLM config created from=%q name=%q model=%q", assessed.config.ID, name, assessed.file.path)
	return siteapi.VLLMConversionResult{NodeID: component.deps.NodeID(), Name: name, Written: true}, nil
}

func (assessed *assessment) mayBeWritten() error {
	request := assessed.request
	switch {
	case request.ConfigSHA256 != assessed.digest:
		return conflict("config_changed", "the old config was changed in the meantime; open the dialog again")
	case assessed.nameIsTaken():
		return conflict(nameTaken, messagesOf(assessed.blockers))
	case len(assessed.blockers) > 0:
		return requestProblem{status: 400, code: "conversion_blocked", message: messagesOf(assessed.blockers)}
	case !assessed.downloads() && assessed.draft == nil:
		return invalid("config and tokenizer files are required")
	case len(assessed.incompatible) > 0 && !request.AllowIncompatible:
		return requestProblem{status: 400, code: "incompatible_model", message: messagesOf(assessed.incompatible)}
	case assessed.downloads() && assessed.download.MarkedUnsafe && !request.ConfirmUnsafe:
		return requestProblem{status: 400, code: "unsafe_repository", message: "Hugging Face has not marked this repository as safe; confirm the download"}
	case assessed.downloads() && request.Revision != assessed.download.Commit:
		return invalid("a download needs the exact commit from the preview")
	}
	if missing := assessed.result.Report.UnconfirmedLosses(request.ConfirmedLosses); len(missing) > 0 {
		return requestProblem{status: 400, code: "unconfirmed_losses", message: "these losses were not confirmed: " + strings.Join(missing, ", ")}
	}
	return nil
}

func (component *Component) writeForExistingFile(assessed *assessment, name string) error {
	digest, err := component.deps.HashModelFile(assessed.file.path)
	if err != nil {
		return err
	}
	snapshot, err := assessed.draft.Keep()
	if err != nil {
		return err
	}
	result, err := vllmconversion.Convert(assessed.source, assessed.target(snapshot, &vllm.GGUFWeights{Path: assessed.file.path, SHA256: digest}))
	if err != nil {
		return err
	}
	return component.createConfig(name, result.Config)
}

func (component *Component) createConfig(name string, config map[string]json.RawMessage) error {
	content, err := encodedConfig(config)
	if err != nil {
		return err
	}
	component.creating.Lock()
	defer component.creating.Unlock()
	err = component.deps.CreateConfig(name, content)
	if errors.Is(err, fs.ErrExist) {
		return conflict(nameTaken, "a config with this name was created in the meantime; choose another name")
	}
	return err
}

func (component *Component) holdsConfig(name string, config map[string]json.RawMessage) bool {
	wanted, err := encodedConfig(config)
	if err != nil {
		return false
	}
	written, err := component.deps.ReadConfig(name)
	return err == nil && bytes.Equal(written.Content, wanted)
}

func encodedConfig(config map[string]json.RawMessage) ([]byte, error) {
	return json.MarshalIndent(config, "", "  ")
}
