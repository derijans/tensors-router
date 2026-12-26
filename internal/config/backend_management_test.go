package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeRouterConfig(t *testing.T, directory string, content string) string {
	t.Helper()
	path := filepath.Join(directory, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func quotedPath(path string) string {
	return "\"" + filepath.ToSlash(path) + "\"\n"
}

func TestManagementDirResolvesToAnAbsolutePath(t *testing.T) {
	directory := t.TempDir()
	storeDir := filepath.Join(directory, "store")
	absoluteDir := filepath.Join(directory, "elsewhere")
	for name, test := range map[string]struct{ line, want string }{
		"empty uses the store directory":          {"", filepath.Join(storeDir, "backends")},
		"relative starts at the config directory": {"backend:\n  management_dir: \"./managed\"\n", filepath.Join(directory, "managed")},
		"absolute stays":                          {"backend:\n  management_dir: " + quotedPath(absoluteDir), absoluteDir},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := Load(writeRouterConfig(t, directory, test.line+"cluster:\n  store_dir: "+quotedPath(storeDir)))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Backend.ManagementDir != test.want {
				t.Fatalf("management dir = %q, want %q", cfg.Backend.ManagementDir, test.want)
			}
		})
	}
}

func TestLoadRefusesUnsafeManagementDirs(t *testing.T) {
	directory := t.TempDir()
	configDir := filepath.Join(directory, "kcpps")
	plainFile := filepath.Join(directory, "file")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plainFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ dir, want string }{
		"drive root":                 {filepath.VolumeName(directory) + string(filepath.Separator), "root of a drive"},
		"the model config directory": {configDir, "inside models.config_dir"},
		"below the model configs":    {filepath.Join(configDir, "missing", "backends"), "inside models.config_dir"},
		"a file":                     {plainFile, "real directory"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeRouterConfig(t, directory, "models:\n  config_dir: "+quotedPath(configDir)+"backend:\n  management_dir: "+quotedPath(test.dir))
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("load error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestManagementDirBesideTheModelConfigsIsAccepted(t *testing.T) {
	directory := t.TempDir()
	path := writeRouterConfig(t, directory, "models:\n  config_dir: "+quotedPath(filepath.Join(directory, "kcpps"))+"backend:\n  management_dir: "+quotedPath(filepath.Join(directory, "kcpps-backends")))
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func linkDirectory(t *testing.T, target string, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("create junction: %v: %s", err, output)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRefusesALinkedManagementDir(t *testing.T) {
	directory := t.TempDir()
	link := filepath.Join(directory, "link")
	linkDirectory(t, t.TempDir(), link)
	path := writeRouterConfig(t, directory, "backend:\n  management_dir: "+quotedPath(link))
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "real directory") {
		t.Fatalf("load error = %v", err)
	}
}

func TestLoadRefusesAManagementDirThatReachesTheModelConfigsThroughALink(t *testing.T) {
	directory := t.TempDir()
	configDir := filepath.Join(directory, "kcpps")
	if err := os.Mkdir(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "link")
	linkDirectory(t, configDir, link)
	path := writeRouterConfig(t, directory, "models:\n  config_dir: "+quotedPath(configDir)+"backend:\n  management_dir: "+quotedPath(filepath.Join(link, "backends")))
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "inside models.config_dir") {
		t.Fatalf("load error = %v", err)
	}
}

func TestStoreDirInsideModelConfigsStillLoadsWithoutManagement(t *testing.T) {
	directory := t.TempDir()
	configDir := filepath.Join(directory, "kcpps")
	cfg, err := Load(writeRouterConfig(t, directory, "models:\n  config_dir: "+quotedPath(configDir)+"cluster:\n  store_dir: "+quotedPath(filepath.Join(configDir, "store"))))
	if err != nil {
		t.Fatalf("a layout that worked before backend management stopped loading: %v", err)
	}
	if err := cfg.CheckManagedBackends(); err == nil || !strings.Contains(err.Error(), "inside models.config_dir") {
		t.Fatalf("managed check error = %v", err)
	}
}

func TestForceSwitchLoadsWithAnUnusableManagementDir(t *testing.T) {
	directory := t.TempDir()
	path := writeRouterConfig(t, directory, "models:\n  config_dir: "+quotedPath(directory)+"backend:\n  force_disable_backend_management: true\n  management_dir: "+quotedPath(directory))
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyTheFullLoadChecksBackendSections(t *testing.T) {
	path := writeRouterConfig(t, t.TempDir(), "kobold:\n  backend_url: \"http://0.0.0.0:5001\"\n")
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "kobold.backend_url") {
		t.Fatalf("full load error = %v", err)
	}
	if _, err := LoadWithoutBackendChecks(path, LoadOptions{}); err != nil {
		t.Fatalf("load without backend checks = %v", err)
	}
}
