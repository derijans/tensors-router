package native

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func assertEmittedFlagsAreUpstreamOptions(t *testing.T, args []string, testdataName string) {
	t.Helper()
	options := loadUpstreamOptions(t, testdataName)
	if unknown := flagsMissingFromUpstream(args, options); len(unknown) > 0 {
		t.Fatalf("emitted flags %v are not options of %s, so the upstream server would refuse to start: %#v", unknown, testdataName, args)
	}
}

func loadUpstreamOptions(t *testing.T, testdataName string) map[string]bool {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", testdataName))
	if err != nil {
		t.Fatalf("read pinned upstream option list: %v", err)
	}
	options := make(map[string]bool)
	for _, line := range strings.Split(string(content), "\n") {
		if option := strings.TrimSpace(line); option != "" {
			options[option] = true
		}
	}
	if len(options) == 0 {
		t.Fatalf("pinned upstream option list %s is empty", testdataName)
	}
	return options
}

func flagsMissingFromUpstream(args []string, options map[string]bool) []string {
	var unknown []string
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--") {
			continue
		}
		flag, _, _ := strings.Cut(arg, "=")
		if !options[flag] && !slices.Contains(unknown, flag) {
			unknown = append(unknown, flag)
		}
	}
	return unknown
}
