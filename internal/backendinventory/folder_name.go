package backendinventory

import (
	"path"
	"regexp"
	"strings"
)

const maximumFolderLabelLength = 60

var (
	unsafeFolderCharacters = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	repeatedDots           = regexp.MustCompile(`\.{2,}`)
	windowsDeviceStem      = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)
)

func InstallationFolder(backendID string, provenance Provenance, installationID string) string {
	return path.Join(backendID, folderLabel(provenance.Version, provenance.Build)+"-"+installationID)
}

func folderLabel(version string, build string) string {
	label := safeFolderText(version)
	if safeBuild := safeFolderText(build); safeBuild != "" {
		label = strings.Trim(label+"-"+safeBuild, "-")
	}
	if len(label) > maximumFolderLabelLength {
		label = strings.Trim(label[:maximumFolderLabelLength], ".-")
	}
	if label == "" {
		return "unknown"
	}
	if windowsDeviceStem.MatchString(label) {
		return "version-" + label
	}
	return label
}

func safeFolderText(value string) string {
	value = unsafeFolderCharacters.ReplaceAllString(value, "-")
	return strings.Trim(repeatedDots.ReplaceAllString(value, "."), ".-")
}
