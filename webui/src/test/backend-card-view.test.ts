import { describe, expect, it } from "vitest";
import { activityMarkup } from "../features/backend-runtimes/activity-view";
import { type BackendCardModel, backendCardMarkup } from "../features/backend-runtimes/backend-card-view";
import { installationDetailsMarkup } from "../features/backend-runtimes/installation-history-view";
import { linkInstallMarkup } from "../features/backend-runtimes/link-install-view";
import { missingRuntimeMarkup } from "../features/backend-runtimes/missing-runtime-view";
import { shownBuildOf } from "../features/backend-runtimes/release-choice-data";
import { releaseChoiceMarkup } from "../features/backend-runtimes/release-choice-view";
import { SafeHTML } from "../lib/safe-html";
import { backend, digest, installation, management, operation } from "./backend-runtimes-fixtures";

const hostile = `"><img src=x onerror=alert(1)>`;

function card(overrides: Partial<BackendCardModel> = {}): string {
  return SafeHTML.render(backendCardMarkup({management: management(), backend: backend(), upload: null, showsAllHistory: false, error: "", now: new Date("2026-12-26T12:00:00Z"), ...overrides}));
}

function buttonFor(markup: string, action: string): string {
  return markup.match(new RegExp(`<button[^>]*data-backend-action="${action}"[^>]*>`))?.[0] ?? "";
}

describe("backend card", () => {
  it("escapes versions, builds, file names, links and errors from outside", () => {
    const stored = installation({version: hostile, build: hostile, source_url: hostile, files: [{name: hostile, sha256: digest, size_bytes: 1}]});
    const shown = backend({
      display_name: hostile,
      wrapper_path: hostile,
      installations: [stored],
      active_installation_id: stored.id,
      unavailable: hostile,
      source: {kind: "github", repository_url: hostile, asset_pattern: hostile, include_prereleases: false, check_interval_hours: 24},
      operation: operation({state: "succeeded", files: stored.files, error: hostile, note: hostile})
    });
    const release = {release_id: hostile, version: hostile, prerelease: false, builds: [{file_name: hostile, label: hostile, files: stored.files, recognized: true, recommended: true, signed: false}]};
    const markup = [
      card({backend: shown, error: hostile, upload: {fileName: hostile, sentBytes: 1, totalBytes: 2}}),
      card({backend: shown}),
      SafeHTML.render(installationDetailsMarkup(hostile, stored)),
      SafeHTML.render(activityMarkup(shown, [{id: 1, installation_id: stored.id, action: hostile, result: "failed", detail: hostile}], false)),
      SafeHTML.render(releaseChoiceMarkup({backendName: hostile, nodeName: hostile, versionInUse: hostile}, {releases: [release], rolling: [release]}, {releaseID: hostile, buildKey: `${hostile}/${hostile}`, activate: true}, hostile)),
      SafeHTML.render(missingRuntimeMarkup({backendName: hostile, nodeName: hostile, versionInUse: hostile}, shownBuildOf({key: "", release, build: release.builds[0]!, rolling: true}), {summary: hostile, steps: [hostile, `https://example.com/${hostile}`]})),
      SafeHTML.render(linkInstallMarkup({backendName: hostile, nodeName: hostile, versionInUse: hostile}, {kind: "link", link_url: hostile, include_prereleases: false, check_interval_hours: 24}))
    ].join("");
    expect(markup).toContain("&lt;img");
    expect(markup).not.toContain("<img");
  });

  it("shows a wrapper whatever decides about the settings", () => {
    for (const enabled of [true, false]) {
      expect(card({management: management({enabled}), backend: backend({wrapper_path: "/opt/llama-wrapper.sh"})})).toContain("/opt/llama-wrapper.sh");
    }
    expect(card()).not.toContain("Wrapper");
  });

  it("calls a file without a checksum not checked, and says when nothing was added", () => {
    const stored = installation({origin: "link", trust: "unchecked"});
    const markup = card({backend: backend({installations: [stored], active_installation_id: stored.id, operation: operation({state: "succeeded", note: "nothing was added"})})});
    expect(markup).toContain("Not checked");
    expect(markup).not.toContain("Checksum from an admin");
    expect(markup).toContain("nothing was added");
  });

  it("keeps cancelling possible while everything else waits for the running action", () => {
    const markup = card({backend: backend({installations: [installation()], operation: operation({step: "waiting_for_idle"})})});
    expect(markup).toContain("Waiting for running requests to finish");
    expect(buttonFor(markup, "cancel-operation")).not.toContain("disabled");
    for (const action of ["upload", "use", "delete-files"]) {
      expect(buttonFor(markup, action)).toContain("disabled");
    }
  });

  it("offers no cancel for a step that cannot be interrupted", () => {
    expect(card({backend: backend({operation: operation({step: "replacing", cancellable: false})})})).not.toContain("cancel-operation");
  });

  it("offers install and upload when no backend is installed", () => {
    const update = {state: "not_installed" as const, found: {release_id: "1", version: "b2", files: [{name: "a.zip", sha256: digest, size_bytes: 1}], trust: "signed" as const, fallback: false, needs_choice: false}};
    const markup = card({backend: backend({update, unavailable: "no llama.cpp backend is installed on this node"})});
    expect(markup).toContain("No backend installed");
    expect(buttonFor(markup, "install-update")).not.toBe("");
    expect(buttonFor(markup, "upload")).not.toBe("");
  });

  it("has no buttons that change something while config.yaml applies", () => {
    const markup = card({management: management({enabled: false, reason: "never_enabled"}), backend: backend({binary_path: "C:/kobold.exe", installations: [installation()]})});
    const actions = [...markup.matchAll(/data-backend-action="([^"]+)"/g)].map(match => match[1]);
    expect(actions).toEqual(["events", "details"]);
    expect(markup).toContain("C:/kobold.exe");
  });
});
