package vllmconvert

import (
	"context"
	"errors"
	"time"

	"tensors-router/internal/downloader"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllmmodelfiles"
)

func (component *Component) startDraft(ctx context.Context, request siteapi.VLLMConversionRequest) (any, error) {
	store, err := component.modelFiles()
	if err != nil {
		return nil, err
	}
	if err := store.RemoveExpiredDrafts(time.Now()); err != nil {
		component.logger.Printf("old config and tokenizer uploads could not be removed: %v", err)
	}
	draft, err := store.NewDraft()
	if err != nil {
		return nil, err
	}
	if request.Repository != "" {
		if err := component.fetchModelFiles(ctx, draft, request, vllmmodelfiles.AcceptedNames()); err != nil {
			return nil, errors.Join(err, draft.Discard())
		}
	}
	return draftView(draft)
}

func (component *Component) fetchModelFiles(ctx context.Context, draft *vllmmodelfiles.Draft, request siteapi.VLLMConversionRequest, names []string) error {
	if err := component.requireDownloader(); err != nil {
		return err
	}
	details, err := component.options.Downloader.Repository(ctx, downloader.RepositoryRequest{Repository: request.Repository, Revision: request.Revision, Token: request.Token})
	if err != nil {
		return err
	}
	if _, err := component.options.Downloader.FetchFiles(ctx, downloader.FileFetchRequest{
		Repository: details.Repository, Commit: details.Commit, Names: names, Folder: draft.Folder(), Token: request.Token,
		MaximumFileBytes: vllmmodelfiles.MaximumFileBytes, MaximumSetBytes: vllmmodelfiles.MaximumSetBytes,
	}); err != nil {
		return err
	}
	return draft.RememberOrigin(vllmmodelfiles.Origin{Repository: details.Repository, Commit: details.Commit})
}

func (component *Component) requireDownloader() error {
	if component.options.Downloader != nil {
		return nil
	}
	return conflict("downloader_unavailable", component.downloaderView().Reason)
}

func (component *Component) downloaderView() siteapi.VLLMConversionDownloader {
	if component.options.Downloader == nil {
		reason := component.options.DownloaderUnavailable
		if reason == "" {
			reason = "the downloader of this node is not available"
		}
		return siteapi.VLLMConversionDownloader{Reason: reason}
	}
	capability := component.options.Downloader.Capability()
	return siteapi.VLLMConversionDownloader{Available: capability.Available, Reason: capability.Reason, TokenConfigured: capability.ConfiguredToken}
}
