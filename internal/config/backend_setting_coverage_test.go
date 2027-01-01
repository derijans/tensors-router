package config_test

import (
	"slices"
	"testing"

	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
)

func TestEveryBackendKeyIsADatabaseSettingOrAKnownException(t *testing.T) {
	staysOutOfTheDatabase := []string{
		"backend.force_disable_backend_management",
		"backend.management_dir",
		"kobold.binary_path",
		"kobold.embeddings_backend_url",
		"llama.binary_path",
		"llama.embeddings_backend_url",
		"sdcpp.binary_path",
		"vllm.binary_location",
		"vllm.data_dir",
		"vllm.dynamic_lora_enabled",
		"vllm.eep_enabled",
		"vllm.external_tools",
		"vllm.manifest_path",
		"vllm.manifest_sha256",
		"vllm.manifest_size",
		"vllm.oci_run_as_image_user",
		"vllm.profile",
		"vllm.trust_remote_code",
		"vllm.trust_request_mm_kwargs",
		"vllm.tuf_repository_url",
		"vllm.tuf_root_path",
		"whispercpp.binary_path",
	}
	inConfigFile := []string{}
	for _, section := range []string{"backend", "kobold", "llama", "sdcpp", "vllm", "whispercpp"} {
		for _, key := range config.SectionKeys(section) {
			inConfigFile = append(inConfigFile, section+"."+key)
		}
	}
	accountedFor := slices.Clone(staysOutOfTheDatabase)
	for _, field := range backendsettings.Fields() {
		accountedFor = append(accountedFor, field.Key)
	}
	slices.Sort(inConfigFile)
	slices.Sort(accountedFor)
	if !slices.Equal(inConfigFile, accountedFor) {
		t.Fatalf("config.yaml backend keys = %v\nsettings and exceptions = %v", inConfigFile, accountedFor)
	}
}
