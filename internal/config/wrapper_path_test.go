package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadWithWrappers(t *testing.T, wrapperOf func(section string) string) (Config, error) {
	t.Helper()
	content := "server:\n  bind: \"127.0.0.1:9999\"\n"
	for _, section := range []string{"kobold", "llama", "sdcpp", "whispercpp"} {
		content += fmt.Sprintf("%s:\n  wrapper_path: %q\n", section, filepath.ToSlash(wrapperOf(section)))
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestEveryBackendSectionTakesItsOwnWrapper(t *testing.T) {
	folder := t.TempDir()
	wrapperOf := func(section string) string { return filepath.Join(folder, section+".exe") }
	cfg, err := loadWithWrappers(t, wrapperOf)
	if err != nil {
		t.Fatal(err)
	}
	for section, got := range map[string]string{
		"kobold": cfg.Kobold.WrapperPath, "llama": cfg.Llama.WrapperPath, "sdcpp": cfg.SDCPP.WrapperPath, "whispercpp": cfg.WhisperCPP.WrapperPath,
	} {
		if filepath.FromSlash(got) != wrapperOf(section) {
			t.Errorf("%s.wrapper_path = %q", section, got)
		}
	}
}

func TestAWrapperOfAnUnusedBackendIsCheckedToo(t *testing.T) {
	_, err := loadWithWrappers(t, func(section string) string {
		if section == "sdcpp" {
			return "relative/wrapper.exe"
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "sdcpp.wrapper_path must be a full path") {
		t.Fatalf("got %v", err)
	}
}
