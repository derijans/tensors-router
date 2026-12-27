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
	ConfirmedURL    string
	ConfirmedSHA256 string
	AcceptUnchecked bool
	Activate        bool
}

func (request LinkInstallRequest) confirms(source backendinventory.Source) error {
	namesOtherLink := request.ConfirmedURL != "" && request.ConfirmedURL != source.LinkURL
	switch {
	case namesOtherLink || !strings.EqualFold(request.ConfirmedSHA256, source.LinkSHA256):
		return ErrSourceChanged
	case source.LinkSHA256 == "" && (request.ConfirmedURL == "" || !request.AcceptUnchecked):
		return ErrUncheckedNotAccepted
	default:
		return nil
	}
}

func (manager *Manager) InstallLink(ctx context.Context, request LinkInstallRequest) (*Operation, error) {
	if err := manager.requireEnabled(); err != nil {
		return nil, err
	}
	source, err := manager.requireSource(ctx, request.BackendID, backendinventory.SourceLink)
	if err != nil {
		return nil, err
	}
	if err := request.confirms(source); err != nil {
		return nil, err
	}
	name, err := linkedFileName(source.LinkURL)
	if err != nil {
		return nil, err
	}
	return manager.Install(InstallRequest{
		BackendID: request.BackendID,
		Provenance: backendinventory.Provenance{
			Build: nameWithoutEnding(name), Origin: backendinventory.OriginLink, Trust: source.LinkTrust(), SourceURL: source.LinkURL,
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
