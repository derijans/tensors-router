package backendmanagement

import (
	"context"
	"io"

	"tensors-router/internal/backendinventory"
)

type UploadRequest struct {
	BackendID string
	FileName  string
	Label     string
	SHA256    string
	SizeBytes int64
	Content   io.ReadCloser
}

func (manager *Manager) InstallUpload(request UploadRequest) (*Operation, error) {
	return manager.Install(InstallRequest{
		BackendID: request.BackendID,
		Provenance: backendinventory.Provenance{
			Version: request.Label, Build: nameWithoutEnding(request.FileName),
			Origin: backendinventory.OriginUploaded, Trust: backendinventory.TrustUploaded,
		},
		Payload: Payload{FileName: request.FileName, SizeBytes: request.SizeBytes, SHA256: request.SHA256, Open: func(context.Context) (io.ReadCloser, error) {
			return request.Content, nil
		}},
	})
}
