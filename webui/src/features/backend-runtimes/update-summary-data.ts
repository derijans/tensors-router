import type { BackendRuntimeOverview, BackendSource, BackendUpdate, FoundBackendRelease, Tone } from "../../types";
import { formatTimeAgo, formatTimestamp } from "../../lib/format-time";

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
    case "installed_not_in_use":
      return summary(`${version} is installed, but not in use`, "info");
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

export function updateSummaryOf(backend: BackendRuntimeOverview, now: Date): UpdateSummary | null {
  return backend.source.kind === "link" ? linkSummary(backend.source, backend.update, now) : updateSummary(backend.update, now);
}

const linkTexts: Partial<Record<BackendUpdate["state"], {text: string; tone: Tone}>> = {
  not_installed: {text: "The file behind the link is not installed yet", tone: "info"},
  installed_not_in_use: {text: "The file behind the link is installed, but not in use", tone: "info"},
  unknown_version: {text: "The server does not say whether the file changed", tone: "warning"},
  up_to_date: {text: "The file behind the link has not changed", tone: "success"},
  available: {text: "The file behind the link changed", tone: "info"}
};

export function linkSummary(source: BackendSource, update: BackendUpdate, now: Date): UpdateSummary | null {
  const general = updateSummary(update, now);
  const linkText = linkTexts[update.state];
  if (!general || !linkText) {
    return general;
  }
  const checked = update.checked_at ? [`Checked ${formatTimeAgo(update.checked_at, now)}`] : [];
  const changedAt = update.found?.published_at ? [`File of ${formatTimestamp(update.found.published_at)}`] : [];
  return {...linkText, offer: "none", error: "", notes: [...storedChecksumNote(source, update), ...changedAt, ...checked]};
}

function storedChecksumNote(source: BackendSource, update: BackendUpdate): string[] {
  const fileFits = update.found?.files[0]?.sha256 === source.link_sha256;
  return update.state === "available" && source.link_sha256 && !fileFits
    ? ["The stored SHA-256 belongs to an earlier file. Change it in the source before you install the new one"]
    : [];
}
