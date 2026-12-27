package backendinventory

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendrelease"
)

type SourceKind string

const (
	SourceOfficial SourceKind = "official"
	SourceGitHub   SourceKind = "github"
	SourceLink     SourceKind = "link"
)

const (
	DefaultCheckInterval  = 24 * time.Hour
	ShortestCheckInterval = time.Hour

	maximumPatternLength = 200
)

type Source struct {
	BackendID          string
	Kind               SourceKind
	RepositoryURL      string
	AssetPattern       string
	IncludePrereleases bool
	LinkURL            string
	LinkSHA256         string
	CheckInterval      time.Duration
	ChangedAt          time.Time
}

func OfficialSource(backendID string) Source {
	return Source{BackendID: backendID, Kind: SourceOfficial, CheckInterval: DefaultCheckInterval}
}

func (source Source) Normalized() (Source, error) {
	kind, known := backendkind.Lookup(source.BackendID)
	if !known {
		return Source{}, fmt.Errorf("unknown backend %q", source.BackendID)
	}
	switch source.Kind {
	case SourceOfficial:
		return source.normalizedOfficial()
	case SourceGitHub:
		return source.normalizedGitHub(kind)
	case SourceLink:
		return source.normalizedLink()
	default:
		return Source{}, fmt.Errorf("unknown backend source %q", source.Kind)
	}
}

func (source Source) normalizedOfficial() (Source, error) {
	official := OfficialSource(source.BackendID)
	if source.CheckInterval != 0 {
		official.CheckInterval = source.CheckInterval
	}
	if official.CheckInterval < ShortestCheckInterval {
		return Source{}, fmt.Errorf("updates can be checked at most every %s", ShortestCheckInterval)
	}
	return official, nil
}

func (source Source) normalizedGitHub(kind backendkind.Kind) (Source, error) {
	repository, err := backendrelease.ParseGitHubRepository(source.RepositoryURL)
	if err != nil {
		return Source{}, fmt.Errorf("the repository address %w", err)
	}
	if repository.IsOfficialFor(kind) {
		return source.normalizedOfficial()
	}
	pattern := strings.TrimSpace(source.AssetPattern)
	if singleLine(pattern, maximumPatternLength) != pattern {
		return Source{}, fmt.Errorf("the file name pattern must be one line of at most %d characters", maximumPatternLength)
	}
	if err := backendrelease.ValidateAssetPattern(pattern); err != nil {
		return Source{}, err
	}
	return Source{
		BackendID: source.BackendID, Kind: SourceGitHub, RepositoryURL: repository.URL(), AssetPattern: pattern,
		IncludePrereleases: source.IncludePrereleases, CheckInterval: DefaultCheckInterval,
	}, nil
}

func (source Source) normalizedLink() (Source, error) {
	link := strings.TrimSpace(source.LinkURL)
	if link == "" {
		return Source{}, errors.New("the source link is missing")
	}
	if err := ValidateStoredURL(link); err != nil {
		return Source{}, err
	}
	digest := strings.ToLower(strings.TrimSpace(source.LinkSHA256))
	if digest != "" && !backendrelease.ValidSHA256(digest) {
		return Source{}, errors.New("the SHA-256 of a source link must have 64 hexadecimal characters, or be empty")
	}
	return Source{BackendID: source.BackendID, Kind: SourceLink, LinkURL: link, LinkSHA256: digest, CheckInterval: DefaultCheckInterval}, nil
}

func (source Source) LinkTrust() Trust {
	if source.LinkSHA256 == "" {
		return TrustUnchecked
	}
	return TrustOperatorChecksum
}

func (source Source) SameOrigin(other Source) bool {
	source.ChangedAt, source.CheckInterval = other.ChangedAt, other.CheckInterval
	return source == other
}

func (source Source) String() string {
	switch source.Kind {
	case SourceGitHub:
		return string(source.Kind) + " " + strings.TrimSpace(source.RepositoryURL+" "+source.AssetPattern)
	case SourceLink:
		return string(source.Kind) + " " + source.LinkURL
	default:
		return string(source.Kind)
	}
}
