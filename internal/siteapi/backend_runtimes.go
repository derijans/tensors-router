package siteapi

import "time"

type BackendRuntimesResponse struct {
	NodeID              string                   `json:"node_id"`
	ConnectionEncrypted bool                     `json:"connection_encrypted"`
	Management          BackendManagementState   `json:"management"`
	Settings            []BackendSetting         `json:"settings"`
	Backends            []BackendRuntimeOverview `json:"backends"`
}

type BackendManagementState struct {
	Enabled              bool     `json:"enabled"`
	Locked               bool     `json:"locked"`
	Reason               string   `json:"reason"`
	Directory            string   `json:"directory"`
	PendingRouterRestart []string `json:"pending_router_restart"`
}

type BackendSetting struct {
	Key         string `json:"key"`
	BackendID   string `json:"backend_id,omitempty"`
	Kind        string `json:"kind"`
	Applies     string `json:"applies"`
	Description string `json:"description"`
	Value       string `json:"value"`
	FileValue   string `json:"file_value"`
}

type BackendRuntimeOverview struct {
	ID                     string                `json:"id"`
	DisplayName            string                `json:"display_name"`
	OfficialRepository     string                `json:"official_repository"`
	BinaryPath             string                `json:"binary_path,omitempty"`
	WrapperPath            string                `json:"wrapper_path,omitempty"`
	Unavailable            string                `json:"unavailable,omitempty"`
	ActiveInstallationID   string                `json:"active_installation_id,omitempty"`
	PreviousInstallationID string                `json:"previous_installation_id,omitempty"`
	Running                []RunningBackend      `json:"running"`
	Installations          []BackendInstallation `json:"installations"`
	Source                 BackendSource         `json:"source"`
	Update                 BackendUpdate         `json:"update"`
	Operation              *BackendOperation     `json:"operation,omitempty"`
}

type RunningBackend struct {
	InstallationID string `json:"installation_id,omitempty"`
	BinaryPath     string `json:"binary_path"`
	Selected       bool   `json:"selected"`
}

type BackendFile struct {
	Name      string `json:"name"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
}

type BackendInstallation struct {
	ID                 string        `json:"id"`
	Version            string        `json:"version"`
	Build              string        `json:"build"`
	Origin             string        `json:"origin"`
	Trust              string        `json:"trust"`
	SourceURL          string        `json:"source_url,omitempty"`
	ReleaseID          string        `json:"release_id,omitempty"`
	ReleasePublishedAt *time.Time    `json:"release_published_at,omitempty"`
	Files              []BackendFile `json:"files"`
	SizeBytes          int64         `json:"size_bytes"`
	FileState          string        `json:"file_state"`
	Managed            bool          `json:"managed"`
	InstalledAt        *time.Time    `json:"installed_at,omitempty"`
}

type BackendSource struct {
	Kind               string     `json:"kind"`
	RepositoryURL      string     `json:"repository_url,omitempty"`
	AssetPattern       string     `json:"asset_pattern,omitempty"`
	IncludePrereleases bool       `json:"include_prereleases"`
	LinkURL            string     `json:"link_url,omitempty"`
	LinkSHA256         string     `json:"link_sha256,omitempty"`
	CheckIntervalHours int        `json:"check_interval_hours"`
	ChangedAt          *time.Time `json:"changed_at,omitempty"`
}

type BackendUpdate struct {
	State       string               `json:"state"`
	CheckedAt   *time.Time           `json:"checked_at,omitempty"`
	SucceededAt *time.Time           `json:"succeeded_at,omitempty"`
	RetryAt     *time.Time           `json:"retry_at,omitempty"`
	Error       string               `json:"error,omitempty"`
	Found       *FoundBackendRelease `json:"found,omitempty"`
}

type FoundBackendRelease struct {
	ReleaseID   string        `json:"release_id"`
	Version     string        `json:"version"`
	PublishedAt *time.Time    `json:"published_at,omitempty"`
	Build       string        `json:"build,omitempty"`
	Files       []BackendFile `json:"files"`
	Trust       string        `json:"trust"`
	Fallback    bool          `json:"fallback"`
	Rolling     bool          `json:"rolling"`
	NeedsChoice bool          `json:"needs_choice"`
	Reason      string        `json:"reason,omitempty"`
}

type BackendOperation struct {
	ID             string        `json:"id"`
	BackendID      string        `json:"backend_id"`
	InstallationID string        `json:"installation_id,omitempty"`
	Action         string        `json:"action"`
	State          string        `json:"state"`
	Step           string        `json:"step,omitempty"`
	ReceivedBytes  int64         `json:"received_bytes"`
	ExpectedBytes  int64         `json:"expected_bytes"`
	Files          []BackendFile `json:"files"`
	Cancellable    bool          `json:"cancellable"`
	Note           string        `json:"note,omitempty"`
	Error          string        `json:"error,omitempty"`
	StartedAt      *time.Time    `json:"started_at,omitempty"`
	FinishedAt     *time.Time    `json:"finished_at,omitempty"`
}

type BackendOperationResponse struct {
	Operation BackendOperation `json:"operation"`
}

type BackendUploadResponse struct {
	Operation BackendOperation `json:"operation"`
	SHA256    string           `json:"sha256"`
}

type BackendEvent struct {
	ID             int64      `json:"id"`
	InstallationID string     `json:"installation_id,omitempty"`
	Action         string     `json:"action"`
	Result         string     `json:"result"`
	Detail         string     `json:"detail,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

type BackendEventsResponse struct {
	Events       []BackendEvent `json:"events"`
	NextBeforeID int64          `json:"next_before_id,omitempty"`
}

type BackendReleasesResponse struct {
	Releases []BackendReleaseChoice `json:"releases"`
	Rolling  []BackendReleaseChoice `json:"rolling"`
}

type BackendReleaseChoice struct {
	ReleaseID   string               `json:"release_id"`
	Version     string               `json:"version"`
	PublishedAt *time.Time           `json:"published_at,omitempty"`
	Prerelease  bool                 `json:"prerelease"`
	Builds      []BackendBuildChoice `json:"builds"`
}

type BackendBuildChoice struct {
	FileName       string                 `json:"file_name"`
	Label          string                 `json:"label"`
	Files          []BackendFile          `json:"files"`
	Recognized     bool                   `json:"recognized"`
	Recommended    bool                   `json:"recommended"`
	Signed         bool                   `json:"signed"`
	Problem        string                 `json:"problem,omitempty"`
	MissingRuntime *BackendMissingRuntime `json:"missing_runtime,omitempty"`
}

type BackendMissingRuntime struct {
	Summary string   `json:"summary"`
	Steps   []string `json:"steps"`
}

type BackendManagementRequest struct {
	Action string `json:"action"`
}

type BackendManagementResponse struct {
	Management  BackendManagementState `json:"management"`
	NotImported []string               `json:"not_imported"`
}

type BackendSettingsRequest struct {
	Values   map[string]string `json:"values"`
	ApplyNow bool              `json:"apply_now"`
}

type BackendSettingsResponse struct {
	Management BackendManagementState `json:"management"`
	Operations []BackendOperation     `json:"operations"`
}

type BackendSourceRequest struct {
	Kind               string `json:"kind"`
	RepositoryURL      string `json:"repository_url"`
	AssetPattern       string `json:"asset_pattern"`
	IncludePrereleases bool   `json:"include_prereleases"`
	LinkURL            string `json:"link_url"`
	LinkSHA256         string `json:"link_sha256"`
	CheckIntervalHours int    `json:"check_interval_hours"`
}

type BackendSourceResponse struct {
	Source BackendSource `json:"source"`
}

type BackendUpdateResponse struct {
	Update BackendUpdate `json:"update"`
}

type BackendInstallRequest struct {
	ReleaseID       string   `json:"release_id"`
	FileName        string   `json:"file_name"`
	SHA256          []string `json:"sha256"`
	LinkURL         string   `json:"link_url"`
	AcceptUnsigned  bool     `json:"accept_unsigned"`
	AcceptUnchecked bool     `json:"accept_unchecked"`
	Activate        bool     `json:"activate"`
}

type BackendActivateRequest struct {
	InstallationID string `json:"installation_id"`
}
