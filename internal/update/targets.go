package update

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
)

type downloadTarget struct {
	Name         string
	URL          string
	URLField     string
	SHA256       string
	SHA256Field  string
	Source       config.BackendUpdateSource
	BinaryPath   string
	DataDir      string
	MetadataName string
}

func (manager *Manager) targets() []downloadTarget {
	if manager.config.Backend.Mode == "llama_sdcpp" {
		return []downloadTarget{
			{
				Name:         backendkind.LlamaServer,
				URL:          manager.config.Updates.LlamaBinaryURL,
				URLField:     "llama_binary_url",
				SHA256:       manager.config.Updates.LlamaSHA256,
				SHA256Field:  "llama_binary_sha256",
				Source:       manager.config.Updates.LlamaSource(),
				BinaryPath:   manager.config.Llama.BinaryPath,
				DataDir:      manager.config.Llama.DataDir,
				MetadataName: metadataFileName(backendkind.LlamaServer),
			},
			{
				Name:         backendkind.SDServer,
				URL:          manager.config.Updates.SDCPPBinaryURL,
				URLField:     "sdcpp_binary_url",
				SHA256:       manager.config.Updates.SDCPPSHA256,
				SHA256Field:  "sdcpp_binary_sha256",
				Source:       manager.config.Updates.SDCPPSource(),
				BinaryPath:   manager.config.SDCPP.BinaryPath,
				DataDir:      manager.config.SDCPP.DataDir,
				MetadataName: metadataFileName(backendkind.SDServer),
			},
			{
				Name:         backendkind.WhisperServer,
				URL:          manager.config.Updates.WhisperCPPBinaryURL,
				URLField:     "whispercpp_binary_url",
				SHA256:       manager.config.Updates.WhisperCPPSHA256,
				SHA256Field:  "whispercpp_binary_sha256",
				Source:       manager.config.Updates.WhisperCPPSource(),
				BinaryPath:   manager.config.WhisperCPP.BinaryPath,
				DataDir:      manager.config.WhisperCPP.DataDir,
				MetadataName: metadataFileName(backendkind.WhisperServer),
			},
		}
	}
	return []downloadTarget{
		{
			Name:         backendkind.KoboldCPP,
			URL:          manager.config.Updates.BinaryURL,
			URLField:     "binary_url",
			SHA256:       manager.config.Updates.BinarySHA256,
			SHA256Field:  "binary_sha256",
			Source:       manager.config.Updates.KoboldSource(),
			BinaryPath:   manager.config.Kobold.BinaryPath,
			DataDir:      manager.config.Kobold.DataDir,
			MetadataName: metadataFileName(backendkind.KoboldCPP),
		},
	}
}

func validateTarget(target downloadTarget) ([]byte, error) {
	if err := validatePayloadURL(target.URL, target.URLField); err != nil {
		return nil, err
	}
	if strings.TrimSpace(target.SHA256) == "" {
		return nil, fmt.Errorf("updates.%s is required for a direct binary URL", target.SHA256Field)
	}
	expectedHash, err := hex.DecodeString(strings.TrimSpace(target.SHA256))
	if err != nil || len(expectedHash) != sha256.Size {
		return nil, fmt.Errorf("updates.%s must be a 64 character SHA-256 hex digest when provided", target.SHA256Field)
	}
	return expectedHash, nil
}

func validatePayloadURL(rawURL string, urlField string) error {
	if rawURL == "" {
		return fmt.Errorf("updates.%s is required", urlField)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" {
		return fmt.Errorf("updates.%s must use https", urlField)
	}
	if parsed.Host == "" {
		return fmt.Errorf("updates.%s must include a host", urlField)
	}
	return nil
}
