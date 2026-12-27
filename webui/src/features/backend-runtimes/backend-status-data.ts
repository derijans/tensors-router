import type { BackendInstallation, BackendManagementState, BackendOrigin, BackendRuntimeOverview, BackendTrust, Tone } from "../../types";
import { lookupOr } from "../../lib/collections";
import { type UpdateOffer, updateSummaryOf } from "./update-summary-data";

export interface LabelledTone {
  label: string;
  tone: Tone;
}

const trustLabels: Record<BackendTrust, LabelledTone> = {
  signed: {label: "Signed", tone: "success"},
  github_checksum: {label: "GitHub checksum, not signed", tone: "warning"},
  operator_checksum: {label: "Checksum from an admin, not signed", tone: "warning"},
  unchecked: {label: "Not checked", tone: "warning"},
  uploaded: {label: "Uploaded, not signed", tone: "neutral"},
  existing: {label: "Already on disk, not checked", tone: "neutral"}
};

const originLabels: Record<BackendOrigin, string> = {
  official: "Official",
  github: "GitHub repository",
  link: "Direct link",
  uploaded: "Upload",
  existing: "Existing file"
};

export function trustLabel(trust: string): LabelledTone {
  return lookupOr(trustLabels, trust, {label: trust, tone: "warning"});
}

export function originLabel(origin: string): string {
  return lookupOr(originLabels, origin, origin);
}

export function installationName(installation: Pick<BackendInstallation, "version" | "build">): string {
  return installation.version || installation.build || "Unknown version";
}

export function versionInUse(backend: BackendRuntimeOverview): string {
  const installation = activeInstallation(backend);
  return installation ? installation.version || installation.build || "the unknown version" : "";
}

export type BackendInUse =
  | {kind: "installation"; installation: BackendInstallation; path: string; problem: string}
  | {kind: "config_file"; path: string}
  | {kind: "none"};

export function backendInUse(management: BackendManagementState, backend: BackendRuntimeOverview): BackendInUse {
  if (!management.enabled) {
    return backend.binary_path ? {kind: "config_file", path: backend.binary_path} : {kind: "none"};
  }
  const installation = activeInstallation(backend);
  return installation ? {kind: "installation", installation, path: installation.managed ? "" : backend.binary_path ?? "", problem: backend.unavailable ?? ""} : {kind: "none"};
}

export function activeInstallation(backend: BackendRuntimeOverview): BackendInstallation | undefined {
  return backend.installations.find(installation => installation.id === backend.active_installation_id);
}

export function outdatedRunningNames(backend: BackendRuntimeOverview): string[] {
  return backend.running
    .filter(running => !running.selected && running.binary_path !== backend.binary_path)
    .map(running => {
      const installation = backend.installations.find(candidate => candidate.id === running.installation_id);
      return installation ? installationName(installation) : running.binary_path;
    });
}

export interface BackendActions {
  busy: boolean;
  install: "update" | "choose" | "link" | "none";
  chooseRelease: boolean;
  check: boolean;
  upload: boolean;
  editSettings: boolean;
  editSource: boolean;
}

const noActions: BackendActions = {busy: false, install: "none", chooseRelease: false, check: false, upload: false, editSettings: false, editSource: false};

export function backendIsBusy(backend: BackendRuntimeOverview, uploading: boolean): boolean {
  return uploading || backend.operation?.state === "running";
}

export function backendActions(management: BackendManagementState, backend: BackendRuntimeOverview, uploading: boolean, now: Date): BackendActions {
  if (!management.enabled || management.locked) {
    return noActions;
  }
  const official = backend.source.kind === "official";
  const offer = official ? updateSummaryOf(backend, now)?.offer ?? "none" : "none";
  return {
    busy: backendIsBusy(backend, uploading),
    install: primaryInstall(backend, offer),
    chooseRelease: official && offer !== "choose",
    check: backend.update.state !== "not_offered" && backend.source.kind !== "github",
    upload: true,
    editSettings: true,
    editSource: true
  };
}

function primaryInstall(backend: BackendRuntimeOverview, offer: UpdateOffer): BackendActions["install"] {
  switch (backend.source.kind) {
    case "link":
      return "link";
    case "github":
      return "choose";
    default:
      return offer === "install" ? "update" : offer;
  }
}
