package backendruntimes

import (
	"net/http"
	"strings"
	"time"

	"tensors-router/internal/backendinventory"
)

const (
	SitePath = "/router/v1/site/backend-runtimes"
	NodePath = "/router/v1/node/backend-runtimes"

	backendPlaceholder      = "{backend}"
	installationPlaceholder = "{installation}"

	viewRelayLimit   = 30 * time.Second
	changeRelayLimit = 6 * time.Minute
)

type managementRequirement int

const (
	inAnyState managementRequirement = iota
	unlessLocked
	whileEnabled
)

type endpoint struct {
	method      string
	pattern     string
	needsAdmin  bool
	requires    managementRequirement
	streamsBody bool
	query       []string
	handle      func(component *Component, w http.ResponseWriter, r *http.Request, target target)
}

type target struct {
	backendID      string
	installationID string
}

var endpoints = []endpoint{
	{method: http.MethodGet, pattern: "", handle: (*Component).showOverview},
	{method: http.MethodGet, pattern: "/{backend}/events", query: []string{"before_id", "limit"}, handle: (*Component).showEvents},
	{method: http.MethodGet, pattern: "/{backend}/releases", needsAdmin: true, requires: whileEnabled, handle: (*Component).showReleases},
	{method: http.MethodPost, pattern: "/management", needsAdmin: true, requires: unlessLocked, handle: (*Component).changeManagement},
	{method: http.MethodPost, pattern: "/settings", needsAdmin: true, requires: whileEnabled, handle: (*Component).changeSettings},
	{method: http.MethodPost, pattern: "/{backend}/source", needsAdmin: true, requires: whileEnabled, handle: (*Component).changeSource},
	{method: http.MethodPost, pattern: "/{backend}/check", needsAdmin: true, requires: whileEnabled, handle: (*Component).checkForUpdate},
	{method: http.MethodPost, pattern: "/{backend}/install", needsAdmin: true, requires: whileEnabled, handle: (*Component).install},
	{method: http.MethodPut, pattern: "/{backend}/upload", needsAdmin: true, requires: whileEnabled, streamsBody: true, query: []string{"filename", "label", "sha256"}, handle: (*Component).upload},
	{method: http.MethodPost, pattern: "/{backend}/activate", needsAdmin: true, requires: whileEnabled, handle: (*Component).activate},
	{method: http.MethodDelete, pattern: "/{backend}/installations/{installation}/files", needsAdmin: true, requires: whileEnabled, handle: (*Component).deleteFiles},
	{method: http.MethodPost, pattern: "/{backend}/operation/cancel", needsAdmin: true, requires: whileEnabled, handle: (*Component).cancelOperation},
}

func (endpoint endpoint) relayLimit() time.Duration {
	if endpoint.needsAdmin {
		return changeRelayLimit
	}
	return viewRelayLimit
}

func (endpoint endpoint) forBackend(backendID string) string {
	return strings.ReplaceAll(endpoint.pattern, backendPlaceholder, backendID)
}

func (endpoint endpoint) targetIn(backendID string, requestedPath string) (target, bool) {
	before, after, namesInstallation := strings.Cut(endpoint.forBackend(backendID), installationPlaceholder)
	if !namesInstallation {
		return target{backendID: backendID}, requestedPath == before
	}
	installationID, hasPrefix := strings.CutPrefix(requestedPath, before)
	installationID, hasSuffix := strings.CutSuffix(installationID, after)
	return target{backendID: backendID, installationID: installationID}, hasPrefix && hasSuffix && backendinventory.ValidInstallationID(installationID)
}

func (endpoint endpoint) pathOf(target target) string {
	return strings.ReplaceAll(endpoint.forBackend(target.backendID), installationPlaceholder, target.installationID)
}
