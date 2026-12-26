import type { BackendFileState, BackendInstallation, BackendManagementState, BackendRuntimeOverview, Tone } from "../../types";
import { lookupOr } from "../../lib/collections";
import { backendIsBusy } from "./backend-status-data";

export const shortHistoryLength = 5;

export type InstallationActionState = "available" | "busy" | "none";

export interface InstallationActions {
  use: InstallationActionState;
  deleteFiles: InstallationActionState;
}

export interface InstallationRow {
  installation: BackendInstallation;
  active: boolean;
  actions: InstallationActions;
  state: {label: string; tone: Tone} | null;
}

const damagedStateLabels: Record<Exclude<BackendFileState, "ready">, {label: string; tone: Tone}> = {
  changed: {label: "Files changed", tone: "danger"},
  missing: {label: "Files missing", tone: "danger"},
  deleting: {label: "Deletion not finished", tone: "warning"},
  files_deleted: {label: "Files deleted", tone: "neutral"}
};

export function installationRows(management: BackendManagementState, backend: BackendRuntimeOverview, uploading: boolean): InstallationRow[] {
  return backend.installations.map(installation => {
    const active = management.enabled && installation.id === backend.active_installation_id;
    return {
      installation,
      active,
      actions: installationActions(management, backend, installation, uploading),
      state: installationState(backend, installation, active)
    };
  });
}

export function shortenedHistory(rows: readonly InstallationRow[]): InstallationRow[] {
  return rows.filter((row, index) => index < shortHistoryLength || row.active);
}

export function installationActions(management: BackendManagementState, backend: BackendRuntimeOverview, installation: BackendInstallation, uploading: boolean): InstallationActions {
  if (!management.enabled || management.locked) {
    return {use: "none", deleteFiles: "none"};
  }
  const offered: InstallationActionState = backendIsBusy(backend, uploading) ? "busy" : "available";
  return {
    use: canBeUsed(backend, installation) ? offered : "none",
    deleteFiles: canBeDeleted(backend, installation) ? offered : "none"
  };
}

function canBeUsed(backend: BackendRuntimeOverview, installation: BackendInstallation): boolean {
  const usedAlready = installation.id === backend.active_installation_id && !backend.unavailable;
  return !usedAlready && installation.file_state !== "deleting" && installation.file_state !== "files_deleted";
}

function canBeDeleted(backend: BackendRuntimeOverview, installation: BackendInstallation): boolean {
  return installation.managed &&
    installation.file_state !== "files_deleted" &&
    installation.id !== backend.active_installation_id &&
    !isRunning(backend, installation);
}

function isRunning(backend: BackendRuntimeOverview, installation: BackendInstallation): boolean {
  return backend.running.some(running => running.installation_id === installation.id);
}

function installationState(backend: BackendRuntimeOverview, installation: BackendInstallation, active: boolean): InstallationRow["state"] {
  if (installation.file_state !== "ready") {
    return lookupOr(damagedStateLabels, installation.file_state, {label: installation.file_state, tone: "warning"});
  }
  if (active) {
    return {label: "In use", tone: "success"};
  }
  return isRunning(backend, installation) ? {label: "Still running", tone: "info"} : null;
}
