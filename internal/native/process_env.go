package native

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func ProcessEnv(binaryPath string, baseEnv []string) []string {
	binaryDir := filepath.Dir(strings.TrimSpace(binaryPath))
	if binaryDir == "" {
		return baseEnv
	}
	if absoluteDir, err := filepath.Abs(binaryDir); err == nil {
		binaryDir = absoluteDir
	}
	return prependEnvPath(baseEnv, nativeLibraryPathEnvName(), binaryDir)
}

func nativeLibraryPathEnvName() string {
	switch runtime.GOOS {
	case "windows":
		return "PATH"
	case "darwin":
		return "DYLD_LIBRARY_PATH"
	default:
		return "LD_LIBRARY_PATH"
	}
}

func prependEnvPath(baseEnv []string, name string, path string) []string {
	if strings.TrimSpace(path) == "" {
		return baseEnv
	}
	prefix := name + "="
	for index, value := range baseEnv {
		key, current, ok := strings.Cut(value, "=")
		if ok && envNameMatches(key, name) {
			updated := path
			if current != "" {
				updated += string(os.PathListSeparator) + current
			}
			env := append([]string{}, baseEnv...)
			env[index] = key + "=" + updated
			return env
		}
	}
	env := append([]string{}, baseEnv...)
	env = append(env, prefix+path)
	return env
}

func envNameMatches(key string, name string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(key, name)
	}
	return key == name
}
