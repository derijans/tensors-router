package vllm

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type InstallSettings struct {
	AllowUnverified bool   `json:"allow_unverified"`
	VLLMVersion     string `json:"vllm_version,omitempty"`
	PythonVersion   string `json:"python_version,omitempty"`
	IndexURL        string `json:"index_url,omitempty"`
	ExtraIndexURL   string `json:"extra_index_url,omitempty"`
}

var pythonVersionRequestPattern = regexp.MustCompile(`^3\.[0-9]+(?:\.[0-9]+)?$`)

func (settings InstallSettings) normalized() InstallSettings {
	settings.VLLMVersion = strings.TrimSpace(settings.VLLMVersion)
	settings.PythonVersion = strings.TrimSpace(settings.PythonVersion)
	settings.IndexURL = strings.TrimSpace(settings.IndexURL)
	settings.ExtraIndexURL = strings.TrimSpace(settings.ExtraIndexURL)
	return settings
}

func (settings InstallSettings) validate() error {
	for _, setting := range []struct {
		name  string
		value string
		check func(string) error
	}{
		{"unverified vLLM version", settings.VLLMVersion, CheckVersionSetting},
		{"unverified Python version", settings.PythonVersion, CheckPythonSetting},
		{"unverified index URL", settings.IndexURL, CheckIndexSetting},
		{"unverified extra index URL", settings.ExtraIndexURL, CheckIndexSetting},
	} {
		if err := setting.check(setting.value); err != nil {
			return fmt.Errorf("%s %w", setting.name, err)
		}
	}
	return nil
}

func (settings InstallSettings) sameInstallAs(other InstallSettings) bool {
	if !settings.AllowUnverified && !other.AllowUnverified {
		return true
	}
	return settings.normalized() == other.normalized()
}

func CheckVersionSetting(value string) error {
	if value != "" && validatePinnedVersion("version", value) != nil {
		return errors.New("must be an exact stable version such as " + SupportedVLLMVersion)
	}
	return nil
}

func CheckPythonSetting(value string) error {
	if value != "" && !pythonVersionRequestPattern.MatchString(value) {
		return errors.New("must look like 3.12 or 3.12.8")
	}
	return nil
}

func CheckIndexSetting(value string) error {
	if value == "" {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return errors.New("must be an absolute HTTP or HTTPS address")
	}
	return nil
}
