package backendmanagement

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTheTestStartNamesAProgramThatThisSystemCannotStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows programs name no loader")
	}
	program := filepath.Join(t.TempDir(), "llama-server")
	if err := os.WriteFile(program, []byte("#!/lib64/loader-of-another-system\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := testStartWithin(t.Context(), time.Minute, program, "--version"); err == nil || !strings.Contains(err.Error(), missingLoaderHint) {
		t.Fatalf("got %v, want the hint about the system", err)
	}
}
