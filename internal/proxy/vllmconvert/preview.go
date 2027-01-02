package vllmconvert

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"tensors-router/internal/downloader"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
)

const (
	suggestionTimeLimit  = 15 * time.Second
	searchedRepositories = 5
)

var quantizationSuffix = regexp.MustCompile(`(?i)[-._](i1[-._])?(ud[-._])?(iq|q)\d[a-z0-9_]*$|[-._](bf16|f16|f32|fp16)$`)

func (component *Component) preview(ctx context.Context, request siteapi.VLLMConversionRequest) (any, error) {
	assessed, err := component.assess(ctx, request)
	if err != nil {
		return nil, err
	}
	name, err := component.nameFor(assessed)
	if err != nil {
		return nil, err
	}
	preview := siteapi.VLLMConversionPreview{
		NodeID: component.deps.NodeID(), Config: assessed.config.ID, ConfigSHA256: assessed.digest, BackendMode: assessed.source.BackendMode,
		Name:         name,
		Model:        assessed.modelView(),
		Files:        orEmpty(assessed.draftFiles),
		Download:     assessed.download,
		Downloader:   component.downloaderView(),
		Originals:    []string{},
		Report:       assessed.result.Report,
		Incompatible: orEmpty(assessed.incompatible),
		Blockers:     orEmpty(assessed.blockers),
		Warnings:     orEmpty(assessed.warnings),
		Guide:        vllm.NewFormatGuide(assessed.file.metadata.Architecture, assessed.node.device, assessed.node.loadsGGUF),
		MemoryShare:  assessed.memoryShare,
	}
	if request.DraftID == "" && request.Repository == "" && len(assessed.file.blockers) == 0 {
		preview.Originals = orEmpty(component.originals(ctx, assessed.file.path, request.SearchByFileName))
	}
	return preview, nil
}

func orEmpty[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

func (assessed *assessment) modelView() siteapi.VLLMConversionModelFile {
	file := assessed.file
	problems := slices.Clone(file.blockers)
	if len(problems) == 0 {
		problems = append(assessed.node.problemsWithGGUF(), problemsOfModel(vllm.GGUFArchitectureIncompatibilities(file.metadata.Architecture))...)
	}
	return siteapi.VLLMConversionModelFile{Path: file.path, SizeBytes: file.sizeBytes, Architecture: file.metadata.Architecture, Usable: len(file.blockers) == 0, Problems: orEmpty(problems)}
}

func (component *Component) originals(ctx context.Context, path string, searchByFileName bool) []string {
	if component.options.Downloader == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, suggestionTimeLimit)
	defer cancel()
	sources := []string{component.deps.OriginOfModelFile(path)}
	if searchByFileName {
		sources = component.repositoriesNamedLike(ctx, path)
	}
	var originals []string
	for _, source := range sources {
		if source == "" {
			continue
		}
		original, err := component.options.Downloader.QuantizedFrom(ctx, source)
		if err != nil {
			component.logger.Printf("the original of Hugging Face repository %q could not be looked up: %v", source, err)
			continue
		}
		if original != "" && !slices.Contains(originals, original) {
			originals = append(originals, original)
		}
	}
	return originals
}

func (component *Component) repositoriesNamedLike(ctx context.Context, path string) []string {
	query := quantizationSuffix.ReplaceAllString(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), "")
	results, err := component.options.Downloader.Search(ctx, downloader.SearchRequest{Query: query, Filters: []string{"gguf"}, Sort: "downloads", Direction: "-1", Limit: searchedRepositories}, "")
	if err != nil {
		component.logger.Printf("Hugging Face search for a model file failed: %v", err)
		return nil
	}
	repositories := make([]string, 0, len(results))
	for _, result := range results {
		repositories = append(repositories, result.ID)
	}
	return repositories
}
