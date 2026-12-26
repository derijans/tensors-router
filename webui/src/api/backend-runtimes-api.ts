import type {
  BackendEventsResponse,
  BackendInstallRequest,
  BackendManagementAction,
  BackendManagementResponse,
  BackendOperationResponse,
  BackendReleasesResponse,
  BackendRuntimesResponse,
  BackendSettingsRequest,
  BackendSettingsResponse,
  BackendSourceRequest,
  BackendUploadResponse
} from "../types";
import { adminTokenHeader } from "./admin-token";
import { api, errorType } from "./client";
import { uploadFile } from "./upload-client";

const errorsAfterAdmission = ["invalid_request_error", "upload_size_required"];

export interface BackendRuntimesTarget {
  nodeID: string;
  adminToken: string;
}

export interface BackendUpload {
  file: File;
  label: string;
  sha256: string;
  signal: AbortSignal;
  onProgress: (sentBytes: number, totalBytes: number) => void;
}

export function getBackendRuntimes(target: BackendRuntimesTarget): Promise<BackendRuntimesResponse> {
  return call(target, "GET", "");
}

export function changeBackendManagement(target: BackendRuntimesTarget, action: BackendManagementAction): Promise<BackendManagementResponse> {
  return call(target, "POST", "/management", {action});
}

export function saveBackendSettings(target: BackendRuntimesTarget, request: BackendSettingsRequest): Promise<BackendSettingsResponse> {
  return call(target, "POST", "/settings", request);
}

export function saveBackendSource(target: BackendRuntimesTarget, backendID: string, request: BackendSourceRequest): Promise<unknown> {
  return call(target, "POST", `/${backendID}/source`, request);
}

export function checkBackendUpdate(target: BackendRuntimesTarget, backendID: string): Promise<unknown> {
  return call(target, "POST", `/${backendID}/check`);
}

export function getBackendReleases(target: BackendRuntimesTarget, backendID: string): Promise<BackendReleasesResponse> {
  return call(target, "GET", `/${backendID}/releases`);
}

export function getBackendEvents(target: BackendRuntimesTarget, backendID: string, beforeID: number): Promise<BackendEventsResponse> {
  return call(target, "GET", `/${backendID}/events`, undefined, beforeID > 0 ? {before_id: String(beforeID)} : {});
}

export function installBackend(target: BackendRuntimesTarget, backendID: string, request: BackendInstallRequest): Promise<BackendOperationResponse> {
  return call(target, "POST", `/${backendID}/install`, request);
}

export function activateBackend(target: BackendRuntimesTarget, backendID: string, installationID: string): Promise<BackendOperationResponse> {
  return call(target, "POST", `/${backendID}/activate`, {installation_id: installationID});
}

export function deleteBackendFiles(target: BackendRuntimesTarget, backendID: string, installationID: string): Promise<BackendOperationResponse> {
  return call(target, "DELETE", `/${backendID}/installations/${encodeURIComponent(installationID)}/files`);
}

export function cancelBackendOperation(target: BackendRuntimesTarget, backendID: string): Promise<BackendOperationResponse> {
  return call(target, "POST", `/${backendID}/operation/cancel`);
}

export async function requireUploadAdmission(target: BackendRuntimesTarget, backendID: string): Promise<void> {
  try {
    await uploadFile({path: runtimesPath(target, `/${backendID}/upload`), file: new Blob([]), headers: adminTokenHeader(target.adminToken)});
  } catch (error) {
    if (!errorsAfterAdmission.includes(errorType(error))) {
      throw error;
    }
  }
}

export function uploadBackend(target: BackendRuntimesTarget, backendID: string, upload: BackendUpload): Promise<BackendUploadResponse> {
  const query: Record<string, string> = {filename: upload.file.name};
  if (upload.label) query.label = upload.label;
  if (upload.sha256) query.sha256 = upload.sha256;
  return uploadFile({
    path: runtimesPath(target, `/${backendID}/upload`, query),
    file: upload.file,
    headers: adminTokenHeader(target.adminToken),
    signal: upload.signal,
    onProgress: upload.onProgress
  });
}

function call<T>(target: BackendRuntimesTarget, method: string, route: string, body?: unknown, query: Record<string, string> = {}): Promise<T> {
  const options: RequestInit = {method, headers: adminTokenHeader(target.adminToken)};
  if (body !== undefined) {
    options.body = JSON.stringify(body);
  }
  return api<T>(runtimesPath(target, route, query), options);
}

function runtimesPath(target: BackendRuntimesTarget, route: string, query: Record<string, string> = {}): string {
  const parameters = new URLSearchParams(target.nodeID ? {node_id: target.nodeID, ...query} : query).toString();
  return `/api/backend-runtimes${route}${parameters ? `?${parameters}` : ""}`;
}
