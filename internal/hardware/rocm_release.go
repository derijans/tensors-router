package hardware

import (
	"context"
	"os"
	"path"
	"regexp"
	"strings"
)

const (
	amdSMICommand        = "amd-smi"
	amdSMIReleaseMarker  = "ROCm version:"
	rocmReleaseFile      = ".info/version"
	rocmLocationVariable = "ROCM_PATH"
)

var releaseNumber = regexp.MustCompile(`^\d+(\.\d+)+`)

func detectROCmRelease(ctx context.Context, detector Detector) string {
	if release := recordedROCmRelease(detector); release != "" {
		return release
	}
	output, ok := probeCommandWithin(ctx, slowProbeLimit, detector, amdSMICommand, "version")
	if !ok {
		return ""
	}
	_, reported, _ := strings.Cut(string(output), amdSMIReleaseMarker)
	return leadingRelease(reported)
}

func recordedROCmRelease(detector Detector) string {
	if detector.ReadFile == nil {
		return ""
	}
	for _, location := range rocmLocations() {
		content, err := detector.ReadFile(path.Join(location, rocmReleaseFile))
		if err != nil {
			continue
		}
		if release := leadingRelease(string(content)); release != "" {
			return release
		}
	}
	return ""
}

func rocmLocations() []string {
	locations := []string{"/opt/rocm", "/opt/rocm/core"}
	if configured := strings.TrimSpace(os.Getenv(rocmLocationVariable)); configured != "" {
		locations = append([]string{configured}, locations...)
	}
	return locations
}

func leadingRelease(text string) string {
	return releaseNumber.FindString(strings.TrimSpace(text))
}
