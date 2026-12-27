package backendruntimes

import (
	"slices"
	"time"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendlaunch"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/siteapi"
)

func (component *Component) managementView() siteapi.BackendManagementState {
	decision := component.settings.Decision()
	return siteapi.BackendManagementState{
		Enabled:              decision.Source == backendsettings.SourceDatabase,
		Locked:               decision.Locked(),
		Reason:               string(decision.Reason),
		Directory:            component.management.ManagementDirectory(),
		PendingRouterRestart: listed(component.settings.PendingRouterRestart()),
	}
}

func settingsView(values []backendsettings.FieldValue) []siteapi.BackendSetting {
	settings := make([]siteapi.BackendSetting, len(values))
	for index, value := range values {
		settings[index] = siteapi.BackendSetting{
			Key: value.Key, BackendID: value.BackendID, Kind: string(value.Kind), Applies: string(value.Applies),
			Description: value.Description, Value: value.Value, FileValue: value.FileValue,
		}
	}
	return settings
}

func backendView(overview backendmanagement.BackendOverview) siteapi.BackendRuntimeOverview {
	view := siteapi.BackendRuntimeOverview{
		ID:                     overview.Kind.ID,
		DisplayName:            overview.Kind.DisplayName,
		OfficialRepository:     overview.Kind.OfficialRepositoryURL,
		BinaryPath:             overview.Selected.BinaryPath,
		WrapperPath:            overview.WrapperPath,
		ActiveInstallationID:   overview.Active.InstallationID,
		PreviousInstallationID: overview.Active.PreviousInstallationID,
		Running:                runningView(overview.Running, overview.Selected),
		Installations:          installationsView(overview.Installations),
		Source:                 sourceView(overview.Source),
		Update:                 updateView(overview.Update),
	}
	if overview.Unavailable != nil {
		view.Unavailable = overview.Unavailable.Error()
	}
	if overview.Operation != nil {
		operation := operationView(*overview.Operation)
		view.Operation = &operation
	}
	return view
}

func runningView(running []backendlaunch.Installation, selected backendlaunch.Installation) []siteapi.RunningBackend {
	view := make([]siteapi.RunningBackend, len(running))
	for index, installation := range running {
		view[index] = siteapi.RunningBackend{
			InstallationID: installation.ID, BinaryPath: installation.BinaryPath, Selected: installation == selected,
		}
	}
	return view
}

func installationsView(installations []backendinventory.Installation) []siteapi.BackendInstallation {
	view := make([]siteapi.BackendInstallation, len(installations))
	for index, installation := range installations {
		view[index] = siteapi.BackendInstallation{
			ID: installation.ID, Version: installation.Version, Build: installation.Build,
			Origin: string(installation.Origin), Trust: string(installation.Trust),
			SourceURL: installation.SourceURL, ReleaseID: installation.ReleaseID, ReleasePublishedAt: knownTime(installation.ReleasePublishedAt),
			Files: filesView(installation.Payloads), SizeBytes: installation.SizeBytes,
			FileState: string(installation.FileState), Managed: installation.Managed(), InstalledAt: knownTime(installation.InstalledAt),
		}
	}
	return view
}

func filesView(payloads []backendinventory.Payload) []siteapi.BackendFile {
	files := make([]siteapi.BackendFile, len(payloads))
	for index, payload := range payloads {
		files[index] = siteapi.BackendFile{Name: payload.Name, SHA256: payload.SHA256, SizeBytes: payload.SizeBytes}
	}
	return files
}

func knownTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func listed(values []string) []string {
	return append([]string{}, slices.Clone(values)...)
}
