package backendmanagement

import (
	"context"
	"net/url"
	"path"
	"strings"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendrelease"
)

type LinkInstallRequest struct {
	BackendID       string
	ConfirmedSHA256 string
	Activate        bool
}

func (manager *Manager) InstallLink(ctx context.Context, request LinkInstallRequest) (*Operation, error) {
	if err := manager.requireEnabled(); err != nil {
		return nil, err
	}
	source, err := manager.requireSource(ctx, request.BackendID, backendinventory.SourceLink)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(request.ConfirmedSHA256, source.LinkSHA256) {
		return nil, ErrSourceChanged
	}
	name, err := linkedFileName(source.LinkURL)
	if err != nil {
		return nil, err
	}
	return manager.Install(InstallRequest{
		BackendID: request.BackendID,
		Provenance: backendinventory.Provenance{
			Build: nameWithoutEnding(name), Origin: backendinventory.OriginLink, Trust: backendinventory.TrustOperatorChecksum, SourceURL: source.LinkURL,
		},
		Payload:  manager.downloads.payload(backendrelease.Asset{Name: name, URL: source.LinkURL, SHA256: source.LinkSHA256}),
		Activate: request.Activate,
	})
}

func linkedFileName(link string) (string, error) {
	parsed, err := url.Parse(link)
	if err != nil {
		return "", invalidRequest("the source link cannot be read")
	}
	name := path.Base(parsed.Path)
	if name == "/" || name == "." {
		return "", invalidRequest("the source link does not name a file")
	}
	return name, nil
}

func nameWithoutEnding(fileName string) string {
	for _, ending := range []string{".zip", ".tar.gz", ".tgz", windowsProgramSuffix} {
		if len(fileName) > len(ending) && strings.EqualFold(fileName[len(fileName)-len(ending):], ending) {
			return fileName[:len(fileName)-len(ending)]
		}
	}
	return fileName
}
