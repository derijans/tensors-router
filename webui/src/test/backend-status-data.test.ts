import { describe, expect, it } from "vitest";
import { backendActions, backendInUse, outdatedRunningNames } from "../features/backend-runtimes/backend-status-data";
import { linkSummary, updateSummary } from "../features/backend-runtimes/update-summary-data";
import type { BackendSource, BackendUpdate, FoundBackendRelease } from "../types";
import { backend, digest, installation, management, operation, otherDigest } from "./backend-runtimes-fixtures";

const now = new Date("2026-12-26T12:00:00Z");

const found: FoundBackendRelease = {
  release_id: "42",
  version: "b13655",
  files: [{name: "llama.zip", sha256: digest, size_bytes: 1024}],
  trust: "signed",
  fallback: false,
  needs_choice: false
};

const states: BackendUpdate["state"][] = ["not_offered", "not_checked", "check_failed", "no_build", "needs_choice", "not_installed", "installed_not_in_use", "unknown_version", "up_to_date", "available"];

describe("update text", () => {
  it("says up to date only for the state that means it", () => {
    const claims = [...states, "something_new" as BackendUpdate["state"]].filter(state => updateSummary({state, found, checked_at: "2026-12-26T11:55:00Z", error: "down"}, now)?.text === "Up to date");
    expect(claims).toEqual(["up_to_date"]);
  });

  it("shows the reason of a failed check together with the last good result, and offers no install from it", () => {
    const summary = updateSummary({state: "check_failed", found, error: "the signed feed has expired", checked_at: "2026-12-26T11:55:00Z", succeeded_at: "2026-12-26T09:00:00Z"}, now);
    expect(summary).toMatchObject({error: "the signed feed has expired", offer: "none"});
    expect(summary?.notes).toEqual(["Checked 5 min ago", "Last good check 3 h ago: newest release b13655"]);
  });

  it("offers a choice instead of an install when the router does not know the build", () => {
    const summary = updateSummary({state: "needs_choice", found: {...found, files: [], needs_choice: true, reason: "the CUDA version is unknown"}}, now);
    expect(summary).toMatchObject({offer: "choose", notes: ["the CUDA version is unknown"]});
  });

  it("offers a choice when the version in use is unknown and the new build is unknown too", () => {
    expect(updateSummary({state: "unknown_version", found: {...found, files: [], needs_choice: true}}, now)?.offer).toBe("choose");
    expect(updateSummary({state: "unknown_version", found}, now)).toMatchObject({offer: "install", text: "b13655 is the newest release. The version in use is unknown"});
  });

  it("gives the reason when no official build exists", () => {
    expect(updateSummary({state: "no_build", found: {...found, files: [], reason: "no official build for this platform (macOS arm64)"}}, now)).toMatchObject({
      text: "No official build of b13655 for this node", offer: "none", notes: ["no official build for this platform (macOS arm64)"]
    });
  });
});

describe("text for a direct link", () => {
  const link: BackendSource = {kind: "link", link_url: "https://example.com/llama.zip", include_prereleases: false, check_interval_hours: 24};

  it("speaks of the file and never offers an update install", () => {
    const texts = states.map(state => linkSummary(link, {state, found, error: "down"}, now));
    expect(new Set(texts.map(summary => summary?.text)).size).toBe(states.length);
    expect(texts.every(summary => summary === null || summary.offer === "none" || summary.text.includes("choose"))).toBe(true);
    expect(linkSummary(link, {state: "available", found}, now)?.text).toBe("The file behind the link changed");
  });

  it("warns when the stored checksum cannot fit the new file", () => {
    const notes = (stored: string): string => linkSummary({...link, link_sha256: stored}, {state: "available", found}, now)?.notes.join(" ") ?? "";
    expect(notes(otherDigest)).toContain("belongs to an earlier file");
    expect(notes(digest)).not.toContain("belongs to an earlier file");
    expect(notes("")).not.toContain("belongs to an earlier file");
  });
});

describe("backend actions", () => {
  const update: BackendUpdate = {state: "available", found};

  it("checks the official source and links, but no other repository", () => {
    const offered = (["official", "github", "link"] as const).map(kind => backendActions(management(), backend({update, source: {kind, include_prereleases: false, check_interval_hours: 24}}), false, now));
    expect(offered.map(actions => [actions.check, actions.install])).toEqual([[true, "update"], [false, "choose"], [true, "link"]]);
  });

  it("offers no check for a link on an older router that cannot do it", () => {
    const older = backend({update: {state: "not_offered"}, source: {kind: "link", include_prereleases: false, check_interval_hours: 24}});
    expect(backendActions(management(), older, false, now)).toMatchObject({check: false, install: "link"});
  });

  it("offers nothing while config.yaml applies", () => {
    for (const state of [management({enabled: false, reason: "never_enabled"}), management({locked: true, enabled: false, reason: "force_disabled"})]) {
      const actions = backendActions(state, backend({update}), false, now);
      expect(Object.values(actions).filter(value => value !== false && value !== "none")).toEqual([]);
    }
  });

  it("is busy while an action or an upload runs", () => {
    expect(backendActions(management(), backend({operation: operation()}), false, now).busy).toBe(true);
    expect(backendActions(management(), backend(), true, now).busy).toBe(true);
    expect(backendActions(management(), backend({operation: operation({state: "failed"})}), false, now).busy).toBe(false);
  });
});

describe("backend in use", () => {
  const stored = installation();

  it("names the binary of config.yaml while management is off, not the stored version", () => {
    const shown = backend({installations: [stored], active_installation_id: stored.id, binary_path: "/usr/local/bin/llama-server"});
    expect(backendInUse(management({enabled: false}), shown)).toEqual({kind: "config_file", path: "/usr/local/bin/llama-server"});
  });

  it("reports only processes that run another program than the selected one", () => {
    const shown = backend({
      installations: [stored],
      binary_path: "/new/llama-server",
      running: [
        {binary_path: "/new/llama-server", selected: false},
        {installation_id: stored.id, binary_path: "/old/llama-server", selected: false}
      ]
    });
    expect(outdatedRunningNames(shown)).toEqual(["b13030"]);
  });
});
