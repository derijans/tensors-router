package backendinventory

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestInstallationFoldersAreSafeWhateverTheVersionSays(t *testing.T) {
	onlyAllowedCharacters := regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	tests := []struct{ version, build, want string }{
		{"b13655", "win-cuda-12.4-x64", "b13655-win-cuda-12.4-x64-0011aabb"},
		{"v1.127", "", "v1.127-0011aabb"},
		{"", "", "unknown-0011aabb"},
		{"../../etc/passwd", "", "etc-passwd-0011aabb"},
		{`..\..\Windows`, "C:evil", "Windows-C-evil-0011aabb"},
		{"CON", "", "version-CON-0011aabb"},
		{"nul.txt", "x64", "version-nul.txt-x64-0011aabb"},
		{"<script>alert(1)</script>", "", "script-alert-1-script-0011aabb"},
		{"größe 日本", "", "gr-e-0011aabb"},
		{strings.Repeat("long", 100), "", strings.Repeat("long", 15) + "-0011aabb"},
	}
	for _, test := range tests {
		folder := InstallationFolder("llama-server", Provenance{Version: test.version, Build: test.build}, "0011aabb")
		name, inBackendFolder := strings.CutPrefix(folder, "llama-server/")
		if !inBackendFolder || name != test.want {
			t.Errorf("folder of %q %q = %q, want llama-server/%s", test.version, test.build, folder, test.want)
		}
		if !onlyAllowedCharacters.MatchString(name) || !filepath.IsLocal(filepath.FromSlash(folder)) {
			t.Errorf("folder %q is not safe", folder)
		}
	}
}
