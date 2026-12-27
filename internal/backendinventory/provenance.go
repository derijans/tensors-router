package backendinventory

import (
	"fmt"
	"net/url"
	"slices"
	"time"

	"tensors-router/internal/backendrelease"
)

type Origin string

const (
	OriginOfficial Origin = "official"
	OriginGitHub   Origin = "github"
	OriginLink     Origin = "link"
	OriginUploaded Origin = "uploaded"
	OriginExisting Origin = "existing"
)

type Trust string

const (
	TrustSigned           Trust = "signed"
	TrustGitHubChecksum   Trust = "github_checksum"
	TrustOperatorChecksum Trust = "operator_checksum"
	TrustUnchecked        Trust = "unchecked"
	TrustUploaded         Trust = "uploaded"
	TrustExisting         Trust = "existing"
)

var trustLevelsByOrigin = map[Origin][]Trust{
	OriginOfficial: {TrustSigned, TrustGitHubChecksum},
	OriginGitHub:   {TrustGitHubChecksum},
	OriginLink:     {TrustOperatorChecksum, TrustUnchecked},
	OriginUploaded: {TrustUploaded},
	OriginExisting: {TrustExisting},
}

const (
	maximumVersionLength   = 100
	maximumReleaseIDLength = 200
	maximumFileNameLength  = 200
)

type Provenance struct {
	Version            string
	Build              string
	Origin             Origin
	Trust              Trust
	SourceURL          string
	ReleaseID          string
	ReleasePublishedAt time.Time
}

func (provenance Provenance) Cleaned() (Provenance, error) {
	if !slices.Contains(trustLevelsByOrigin[provenance.Origin], provenance.Trust) {
		return Provenance{}, fmt.Errorf("a backend of origin %q cannot have the trust level %q", provenance.Origin, provenance.Trust)
	}
	if err := ValidateStoredURL(provenance.SourceURL); err != nil {
		return Provenance{}, err
	}
	provenance.Version = singleLine(provenance.Version, maximumVersionLength)
	provenance.Build = singleLine(provenance.Build, maximumVersionLength)
	provenance.ReleaseID = singleLine(provenance.ReleaseID, maximumReleaseIDLength)
	return provenance, nil
}

func ValidateStoredURL(sourceURL string) error {
	if sourceURL == "" {
		return nil
	}
	if err := backendrelease.ValidateHTTPSURL(sourceURL); err != nil {
		return fmt.Errorf("the source link %w", err)
	}
	parsed, err := url.Parse(sourceURL)
	if err != nil {
		return err
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return fmt.Errorf("the source link must not contain a user name, password, query or fragment, because the router database can be downloaded")
	}
	return nil
}

func CleanFileName(name string) string {
	return shortenedInTheMiddle(singleLine(name, len(name)), maximumFileNameLength)
}
