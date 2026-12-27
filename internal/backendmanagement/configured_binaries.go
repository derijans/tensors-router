package backendmanagement

import (
	"strings"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/config"
)

type configuredBinary struct {
	kind    backendkind.Kind
	path    string
	dataDir string
}

func configuredBinaries(cfg config.Config) []configuredBinary {
	sections := map[string]configuredBinary{
		backendkind.KoboldCPP:     {path: cfg.Kobold.BinaryPath, dataDir: cfg.Kobold.DataDir},
		backendkind.LlamaServer:   {path: cfg.Llama.BinaryPath, dataDir: cfg.Llama.DataDir},
		backendkind.SDServer:      {path: cfg.SDCPP.BinaryPath, dataDir: cfg.SDCPP.DataDir},
		backendkind.WhisperServer: {path: cfg.WhisperCPP.BinaryPath, dataDir: cfg.WhisperCPP.DataDir},
	}
	binaries := make([]configuredBinary, 0, len(sections))
	for _, kind := range backendkind.All() {
		binary := sections[kind.ID]
		binary.kind = kind
		binaries = append(binaries, binary)
	}
	return binaries
}

func wrapperPathOf(cfg config.Config, backendID string) string {
	return map[string]string{
		backendkind.KoboldCPP:     cfg.Kobold.WrapperPath,
		backendkind.LlamaServer:   cfg.Llama.WrapperPath,
		backendkind.SDServer:      cfg.SDCPP.WrapperPath,
		backendkind.WhisperServer: cfg.WhisperCPP.WrapperPath,
	}[backendID]
}

func ConfiguredSelections(cfg config.Config) map[string]*backendlaunch.Selection {
	selections := map[string]*backendlaunch.Selection{}
	for _, binary := range configuredBinaries(cfg) {
		selection := backendlaunch.NewSelection(binary.kind.DisplayName)
		binary.selectIn(selection)
		selections[binary.kind.ID] = selection
	}
	return selections
}

func (binary configuredBinary) selectIn(selection *backendlaunch.Selection) {
	if strings.TrimSpace(binary.path) == "" {
		selection.Withhold(&backendlaunch.NotInstalledError{BackendName: binary.kind.DisplayName})
		return
	}
	selection.Select(backendlaunch.Installation{BinaryPath: binary.path})
}
