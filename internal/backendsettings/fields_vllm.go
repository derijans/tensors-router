package backendsettings

import (
	"errors"
	"fmt"
	"strings"

	"tensors-router/internal/config"
	"tensors-router/internal/vllm"
)

var errCredentialsStayOut = errors.New("contains a user name or password, and secrets are not stored in the router database because it can be downloaded")

func vllmFields() []Field {
	setting := func(key string, description string) fieldText {
		return fieldText{key: "vllm." + key, backendID: vllm.BackendID, applies: AppliesAtNextInstall, description: description}
	}
	return []Field{
		booleanField(setting("allow_unverified_install", "Allows installing vLLM from public package indexes. Nothing checks those packages against a signed or pinned list."),
			func(cfg *config.Config) *bool { return &cfg.VLLM.AllowUnverifiedInstall }),
		checkedField(setting("unverified_vllm_version", "vLLM version for CUDA. Empty: "+vllm.SupportedVLLMVersion+", the only version this router installs for CPU and ROCm."),
			vllm.CheckVersionSetting, func(cfg *config.Config) *string { return &cfg.VLLM.UnverifiedVLLMVersion }),
		checkedField(setting("unverified_python_version", "Python version for CPU and CUDA. Empty: 3.12. ROCm always uses 3.14."),
			vllm.CheckPythonSetting, func(cfg *config.Config) *string { return &cfg.VLLM.UnverifiedPythonVersion }),
		packageIndexField(setting("unverified_index_url", "Package index used instead of PyPI, for example a local mirror. Applies to every device."),
			func(cfg *config.Config) *string { return &cfg.VLLM.UnverifiedIndexURL }),
		packageIndexField(setting("unverified_extra_index_url", "Additional package index. Applies to CUDA only."),
			func(cfg *config.Config) *string { return &cfg.VLLM.UnverifiedExtraIndexURL }),
	}
}

func checkedField(text fieldText, check func(string) error, target func(*config.Config) *string) Field {
	field := stringField(text, target)
	field.normalize = func(value string) (string, error) {
		value = strings.TrimSpace(value)
		if err := check(value); err != nil {
			return "", fmt.Errorf("%s %w", text.key, err)
		}
		return value, nil
	}
	return field
}

func packageIndexField(text fieldText, target func(*config.Config) *string) Field {
	field := checkedField(text, checkStoredIndex, target)
	field.staysInFile = containsURLCredentials
	return field
}

func checkStoredIndex(value string) error {
	if err := vllm.CheckIndexSetting(value); err != nil {
		return err
	}
	if containsURLCredentials(value) {
		return errCredentialsStayOut
	}
	return nil
}
