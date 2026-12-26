import type { BackendInstallation, BackendManagementState, BackendOperation, BackendRuntimeOverview, BackendRuntimesResponse, BackendSetting } from "../types";

export const digest = "a".repeat(64);
export const otherDigest = "b".repeat(64);

export function management(overrides: Partial<BackendManagementState> = {}): BackendManagementState {
  return {enabled: true, locked: false, reason: "enabled", directory: "/data/backends", pending_router_restart: [], ...overrides};
}

export function installation(overrides: Partial<BackendInstallation> = {}): BackendInstallation {
  return {
    id: "0000000a",
    version: "b13030",
    build: "Windows CUDA 12.4",
    origin: "official",
    trust: "signed",
    files: [{name: "llama.zip", sha256: digest, size_bytes: 1024}],
    size_bytes: 2048,
    file_state: "ready",
    managed: true,
    installed_at: "2026-12-12T10:00:00Z",
    ...overrides
  };
}

export function operation(overrides: Partial<BackendOperation> = {}): BackendOperation {
  return {id: "op", backend_id: "llama-server", action: "install", state: "running", received_bytes: 0, expected_bytes: 0, files: [], cancellable: true, ...overrides};
}

export function backend(overrides: Partial<BackendRuntimeOverview> = {}): BackendRuntimeOverview {
  return {
    id: "llama-server",
    display_name: "llama.cpp",
    official_repository: "https://github.com/ggml-org/llama.cpp",
    running: [],
    installations: [],
    source: {kind: "official", include_prereleases: false, check_interval_hours: 24},
    update: {state: "not_checked"},
    ...overrides
  };
}

export function setting(overrides: Partial<BackendSetting> = {}): BackendSetting {
  return {key: "llama.extra_args", backend_id: "llama-server", kind: "string_list", applies: "backend_start", description: "Arguments", value: "[]", file_value: "[]", ...overrides};
}

export function overview(overrides: Partial<BackendRuntimesResponse> = {}): BackendRuntimesResponse {
  return {node_id: "atlas", connection_encrypted: true, management: management(), settings: [], backends: [backend()], ...overrides};
}
