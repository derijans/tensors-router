package backendmanagement

import (
	"context"
	"strings"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/config"
)

type configuredSource struct {
	backendID string
	keyPrefix string
	values    config.BackendUpdateSource
}

func configuredSources(updates config.UpdatesConfig) []configuredSource {
	return []configuredSource{
		{backendID: backendkind.KoboldCPP, keyPrefix: "updates.binary_", values: updates.KoboldSource()},
		{backendID: backendkind.LlamaServer, keyPrefix: "updates.llama_", values: updates.LlamaSource()},
		{backendID: backendkind.SDServer, keyPrefix: "updates.sdcpp_", values: updates.SDCPPSource()},
		{backendID: backendkind.WhisperServer, keyPrefix: "updates.whispercpp_", values: updates.WhisperCPPSource()},
	}
}

func (configured configuredSource) linkKey() string {
	if configured.backendID == backendkind.KoboldCPP {
		return configured.keyPrefix + "url"
	}
	return configured.keyPrefix + "binary_url"
}

func (configured configuredSource) imported(includePrereleases bool) (source backendinventory.Source, notImported []string) {
	official := backendinventory.OfficialSource(configured.backendID)
	if link := strings.TrimSpace(configured.values.BinaryURL); link != "" {
		source, err := backendinventory.Source{BackendID: configured.backendID, Kind: backendinventory.SourceLink, LinkURL: link, LinkSHA256: configured.values.SHA256}.Normalized()
		if err != nil {
			return official, []string{configured.linkKey()}
		}
		return source, nil
	}
	if strings.TrimSpace(configured.values.RepositoryURL) == "" {
		return official, nil
	}
	source, err := backendinventory.Source{
		BackendID: configured.backendID, Kind: backendinventory.SourceGitHub, RepositoryURL: configured.values.RepositoryURL,
		AssetPattern: configured.values.AssetGlob, IncludePrereleases: includePrereleases,
	}.Normalized()
	if err != nil {
		return official, []string{configured.keyPrefix + "repository_url"}
	}
	if source.Kind == backendinventory.SourceOfficial && strings.TrimSpace(configured.values.AssetGlob) != "" {
		notImported = []string{configured.keyPrefix + "asset_glob"}
	}
	return source, notImported
}

func importSources(ctx context.Context, records backendinventory.Records, updates config.UpdatesConfig) (notImported []string, err error) {
	for _, configured := range configuredSources(updates) {
		source, skipped := configured.imported(updates.IncludePrereleases)
		previous, err := records.Source(ctx, configured.backendID)
		if err != nil {
			return nil, err
		}
		if previous.SameOrigin(source) {
			source.CheckInterval = previous.CheckInterval
		}
		if err := replaceSource(ctx, records, source); err != nil {
			return nil, err
		}
		notImported = append(notImported, skipped...)
	}
	return notImported, nil
}

func importSourcesOnce(ctx context.Context, records backendinventory.Records, updates config.UpdatesConfig) ([]string, error) {
	imported, err := records.HasSources(ctx)
	if err != nil || imported {
		return nil, err
	}
	return importSources(ctx, records, updates)
}
