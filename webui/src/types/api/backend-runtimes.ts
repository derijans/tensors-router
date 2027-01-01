export type BackendManagementReason = "never_enabled" | "switched_off" | "enabled" | "force_disabled";

export interface BackendManagementState {
  enabled: boolean;
  locked: boolean;
  reason: BackendManagementReason;
  directory: string;
  pending_router_restart: string[];
}

export type BackendSettingKind = "string" | "integer" | "boolean" | "string_list";

export interface BackendSetting {
  key: string;
  backend_id?: string;
  kind: BackendSettingKind;
  applies: "router_restart" | "backend_start" | "next_install";
  description: string;
  value: string;
  file_value: string;
}

export interface BackendFile {
  name: string;
  sha256: string;
  size_bytes: number;
}

export type BackendTrust = "signed" | "github_checksum" | "operator_checksum" | "unchecked" | "uploaded" | "existing";

export type BackendOrigin = "official" | "github" | "link" | "uploaded" | "existing";

export type BackendFileState = "ready" | "changed" | "missing" | "deleting" | "files_deleted";

export interface BackendInstallation {
  id: string;
  version: string;
  build: string;
  origin: BackendOrigin;
  trust: BackendTrust;
  source_url?: string;
  release_id?: string;
  release_published_at?: string;
  files: BackendFile[];
  size_bytes: number;
  file_state: BackendFileState;
  managed: boolean;
  installed_at?: string;
}

export interface RunningBackend {
  installation_id?: string;
  binary_path: string;
  selected: boolean;
}

export type BackendSourceKind = "official" | "github" | "link";

export interface BackendSource {
  kind: BackendSourceKind;
  repository_url?: string;
  asset_pattern?: string;
  include_prereleases: boolean;
  link_url?: string;
  link_sha256?: string;
  check_interval_hours: number;
  changed_at?: string;
}

export type BackendUpdateState =
  | "not_offered"
  | "not_checked"
  | "check_failed"
  | "no_build"
  | "needs_choice"
  | "not_installed"
  | "installed_not_in_use"
  | "unknown_version"
  | "up_to_date"
  | "available";

export interface FoundBackendRelease {
  release_id: string;
  version: string;
  published_at?: string;
  build?: string;
  files: BackendFile[];
  trust: BackendTrust;
  fallback: boolean;
  rolling?: boolean;
  needs_choice: boolean;
  reason?: string;
}

export interface BackendUpdate {
  state: BackendUpdateState;
  checked_at?: string;
  succeeded_at?: string;
  retry_at?: string;
  error?: string;
  found?: FoundBackendRelease;
}

export type BackendOperationState = "running" | "succeeded" | "failed" | "cancelled";

export interface BackendOperation {
  id: string;
  backend_id: string;
  installation_id?: string;
  action: string;
  state: BackendOperationState;
  step?: string;
  received_bytes: number;
  expected_bytes: number;
  files: BackendFile[];
  cancellable: boolean;
  note?: string;
  error?: string;
  started_at?: string;
  finished_at?: string;
}

export interface BackendRuntimeOverview {
  id: string;
  display_name: string;
  official_repository: string;
  binary_path?: string;
  wrapper_path?: string;
  unavailable?: string;
  active_installation_id?: string;
  previous_installation_id?: string;
  running: RunningBackend[];
  installations: BackendInstallation[];
  source: BackendSource;
  update: BackendUpdate;
  operation?: BackendOperation;
}

export interface BackendRuntimesResponse {
  node_id: string;
  connection_encrypted: boolean;
  management: BackendManagementState;
  settings: BackendSetting[];
  backends: BackendRuntimeOverview[];
}

export type BackendManagementAction = "enable" | "disable" | "import_again";

export interface BackendManagementResponse {
  management: BackendManagementState;
  not_imported: string[];
}

export interface BackendSettingsRequest {
  values: Record<string, string>;
  apply_now: boolean;
}

export interface BackendSettingsResponse {
  management: BackendManagementState;
  operations: BackendOperation[];
}

export interface BackendSourceRequest {
  kind: BackendSourceKind;
  repository_url?: string;
  asset_pattern?: string;
  include_prereleases?: boolean;
  link_url?: string;
  link_sha256?: string;
  check_interval_hours?: number;
}

export interface BackendMissingRuntime {
  summary: string;
  steps: string[];
}

export interface BackendBuildChoice {
  file_name: string;
  label: string;
  files: BackendFile[];
  recognized: boolean;
  recommended: boolean;
  signed: boolean;
  problem?: string;
  missing_runtime?: BackendMissingRuntime;
}

export interface BackendReleaseChoice {
  release_id: string;
  version: string;
  published_at?: string;
  prerelease: boolean;
  builds: BackendBuildChoice[];
}

export interface BackendReleasesResponse {
  releases: BackendReleaseChoice[];
  rolling?: BackendReleaseChoice[];
}

export interface BackendInstallRequest {
  release_id?: string;
  file_name?: string;
  sha256: string[];
  link_url?: string;
  accept_unsigned?: boolean;
  accept_unchecked?: boolean;
  activate: boolean;
}

export interface BackendOperationResponse {
  operation: BackendOperation;
}

export interface BackendUploadResponse {
  operation: BackendOperation;
  sha256: string;
}

export interface BackendEvent {
  id: number;
  installation_id?: string;
  action: string;
  result: BackendOperationState;
  detail?: string;
  started_at?: string;
  finished_at?: string;
}

export interface BackendEventsResponse {
  events: BackendEvent[];
  next_before_id?: number;
}
