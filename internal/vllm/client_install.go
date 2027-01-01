package vllm

import (
	"context"
	"errors"
	"slices"
)

var ErrCompanionTooOld = errors.New("the vLLM companion on this node is older than the router; update it together with the router")

func (client *Client) InstallProfiles(ctx context.Context, settings InstallSettings) ([]InstallProfile, error) {
	if !slices.Contains(client.capabilities, capabilityInstallProfiles) {
		return nil, ErrCompanionTooOld
	}
	var profiles []InstallProfile
	err := client.call(ctx, "profiles", settings, &profiles)
	return profiles, err
}

func (client *Client) withUnderstoodSettings(request InitRequest) (InitRequest, error) {
	if request.Settings == nil || slices.Contains(client.capabilities, capabilityInstallSettings) {
		return request, nil
	}
	if !request.Settings.sameInstallAs(client.startSettings) {
		return InitRequest{}, ErrCompanionTooOld
	}
	request.Settings = nil
	return request, nil
}
