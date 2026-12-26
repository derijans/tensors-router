import type { BackendInstallation, BackendManagementState, BackendOrigin, BackendRuntimeOverview, BackendTrust, BackendUpdate, FoundBackendRelease, Tone } from "../../types";
import { lookupOr } from "../../lib/collections";
import { formatTimeAgo, formatTimestamp } from "../../lib/format-time";

export interface LabelledTone {
  label: string;
  tone: Tone;
}

const trustLabels: Record<BackendTrust, LabelledTone> = {
  signed: {label: "Signed", tone: "success"},
  github_checksum: {label: "GitHub checksum, not signed", tone: "warning"},
  operator_checksum: {label: "Checksum from an admin, not signed", tone: "warning"},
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

export type UpdateOffer = "install" | "choose" | "none";

export interface UpdateSummary {
  text: string;
  tone: Tone;
  notes: string[];
  error: string;
  offer: UpdateOffer;
}

export function updateSummary(update: BackendUpdate, now: Date): UpdateSummary | null {
  const found = update.found;
  const version = found?.version || "A release";
  const checked = update.checked_at ? [`Checked ${formatTimeAgo(update.checked_at, now)}`] : [];
  const reason = found?.reason ? [found.reason] : [];
  const summary = (text: string, tone: Tone, offer: UpdateOffer = "none", notes: string[] = []): UpdateSummary => ({text, tone, offer, notes: [...notes, ...checked], error: ""});
  switch (update.state) {
    case "not_offered":
      return null;
    case "not_checked":
      return summary("Not checked yet", "neutral");
    case "check_failed":
      return {text: "The last check failed", tone: "danger", offer: "none", notes: [...checked, ...retryNote(update), ...lastGoodResult(update, now)], error: update.error || "The router gave no reason."};
    case "no_build":
      return summary(found?.version ? `No official build of ${found.version} for this node` : "No official build for this node", "warning", "none", reason);
    case "needs_choice":
      return summary(`${version} is available, choose a build`, "info", "choose", reason);
    case "not_installed":
      return summary(`${version} can be installed`, "info", installOffer(found), reason);
    case "unknown_version":
      return summary(`${version} is the newest release. The version in use is unknown`, "info", installOffer(found), reason);
    case "available":
      return summary(`${version} is available`, "info", installOffer(found), reason);
    case "up_to_date":
      return summary("Up to date", "success");
    default:
      return summary("Update status unknown", "warning");
  }
}

function installOffer(found: FoundBackendRelease | undefined): UpdateOffer {
  if (!found) {
    return "none";
  }
  return found.needs_choice || found.files.length === 0 ? "choose" : "install";
}

function retryNote(update: BackendUpdate): string[] {
  return update.retry_at ? [`Next try possible after ${formatTimestamp(update.retry_at)}`] : [];
}

function lastGoodResult(update: BackendUpdate, now: Date): string[] {
  if (!update.found || !update.succeeded_at) {
    return [];
  }
  return [`Last good check ${formatTimeAgo(update.succeeded_at, now)}: newest release ${update.found.version}`];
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
  const offer = official ? updateSummary(backend.update, now)?.offer ?? "none" : "none";
  return {
    busy: backendIsBusy(backend, uploading),
    install: primaryInstall(backend, offer),
    chooseRelease: official && offer !== "choose",
    check: official,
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
