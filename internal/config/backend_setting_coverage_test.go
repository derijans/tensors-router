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
		"whispercpp.binary_path",
	}
	inConfigFile := []string{}
	for _, section := range []string{"backend", "kobold", "llama", "sdcpp", "whispercpp"} {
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
