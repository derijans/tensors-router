package backendarchive

import (
	"net/url"
	"strings"
)

type Format string

const (
	FormatNone  Format = ""
	FormatZip   Format = "zip"
	FormatTarGz Format = "tar.gz"
)

func DetectFormat(fileName string) Format {
	fileName = strings.ToLower(fileName)
	switch {
	case strings.HasSuffix(fileName, ".zip"):
		return FormatZip
	case strings.HasSuffix(fileName, ".tar.gz") || strings.HasSuffix(fileName, ".tgz"):
		return FormatTarGz
	default:
		return FormatNone
	}
}

func DetectFormatOfURL(address string) Format {
	parsed, err := url.Parse(address)
	if err != nil {
		return FormatNone
	}
	return DetectFormat(parsed.Path)
}
