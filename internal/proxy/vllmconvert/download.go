package vllmconvert

import (
	"context"
	"errors"
	"fmt"

	"tensors-router/internal/downloader"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllmconversion"
	"tensors-router/internal/vllmmodelfiles"
)

func (component *Component) assessDownload(ctx context.Context, assessed *assessment) error {
	if err := component.requireDownloader(); err != nil {
		return err
	}
	request := assessed.request
	details, err := component.options.Downloader.Repository(ctx, downloader.RepositoryRequest{Repository: request.Repository, Revision: request.Revision, Token: request.Token})
	if err != nil {
		return err
	}
	facts, err := component.factsOfRepository(ctx, request, details)
	if err != nil {
		return err
	}
	judged := vllmconversion.JudgeRepository(details.Files, facts, assessed.node.device)
	capability := component.options.Downloader.Capability()
	assessed.facts = facts
	assessed.incompatible, assessed.blockers = judged.Incompatible, judged.Blockers
	assessed.download = &siteapi.VLLMConversionDownload{
		Repository: details.Repository, Commit: details.Commit, Format: judged.Format,
		TotalBytes: judged.TotalBytes, WeightBytes: judged.WeightBytes, DuplicateBytes: judged.DuplicateBytes,
		FreeBytes: capability.FreeBytes, ReservedBytes: capability.FreeSpaceReserveBytes,
		MarkedUnsafe: details.Security != "" && details.Security != "safe",
	}
	if len(details.Skipped) > 0 {
		assessed.blockers = append(assessed.blockers, vllmconversion.Problem{Code: "file_not_downloadable", Message: fmt.Sprintf("%q cannot be downloaded: %s", details.Skipped[0].Path, details.Skipped[0].Reason)})
	}
	if capability.FreeBytes > 0 && judged.TotalBytes > capability.FreeBytes-capability.FreeSpaceReserveBytes {
		assessed.blockers = append(assessed.blockers, vllmconversion.Problem{Code: "not_enough_space", Message: "There is not enough free space for this download."})
	}
	return nil
}

func (component *Component) factsOfRepository(ctx context.Context, request siteapi.VLLMConversionRequest, details downloader.RepositoryDetails) (vllmmodelfiles.Facts, error) {
	names := make([]string, 0, len(details.Files))
	var wanted []string
	for _, file := range details.Files {
		names = append(names, file.Path)
		if vllmmodelfiles.DescribesModel(file.Path) {
			wanted = append(wanted, file.Path)
		}
	}
	if len(vllmmodelfiles.MissingParts(names)) > 0 {
		return vllmmodelfiles.Facts{}, nil
	}
	store, err := component.modelFiles()
	if err != nil {
		return vllmmodelfiles.Facts{}, err
	}
	draft, err := store.NewDraft()
	if err != nil {
		return vllmmodelfiles.Facts{}, err
	}
	request.Repository, request.Revision = details.Repository, details.Commit
	facts, err := vllmmodelfiles.Facts{}, component.fetchModelFiles(ctx, draft, request, wanted)
	if err == nil {
		facts, err = draft.Facts()
	}
	return facts, errors.Join(err, draft.Discard())
}
