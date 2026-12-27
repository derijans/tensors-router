import { describe, expect, it } from "vitest";
import { linkInstallMarkup } from "../features/backend-runtimes/link-install-view";
import { missingRuntimeMarkup } from "../features/backend-runtimes/missing-runtime-view";
import { type OfferedBuild, initialReleaseSelection, linkInstallRequest, offeredBuilds, releaseInstallRequest, selectRelease, selectedBuild, shownBuildOf, shownBuildOfUpdate } from "../features/backend-runtimes/release-choice-data";
import { installConfirmationMarkup, releaseChoiceMarkup } from "../features/backend-runtimes/release-choice-view";
import { SafeHTML } from "../lib/safe-html";
import type { BackendBuildChoice, BackendReleaseChoice, BackendReleasesResponse, BackendSource } from "../types";
import { digest, otherDigest } from "./backend-runtimes-fixtures";

function build(fileName: string, overrides: Partial<BackendBuildChoice> = {}): BackendBuildChoice {
  return {
    file_name: fileName,
    label: fileName,
    files: [{name: fileName, sha256: digest, size_bytes: 1024}, {name: "cudart.zip", sha256: otherDigest, size_bytes: 2048}],
    recognized: true,
    recommended: false,
    signed: false,
    ...overrides
  };
}

function release(id: string, ...builds: BackendBuildChoice[]): BackendReleaseChoice {
  return {release_id: id, version: `b${id}`, prerelease: false, builds};
}

function offered(candidate: BackendBuildChoice, rolling = false): OfferedBuild {
  return {key: `2/${candidate.file_name}`, release: release("2", candidate), build: candidate, rolling};
}

const choices: BackendReleasesResponse = {
  releases: [
    release("2", build("cpu.zip", {signed: true}), build("cuda.zip", {recommended: true})),
    release("1", build("old-a.zip"), build("old-b.zip"))
  ]
};
const place = {backendName: "llama.cpp", nodeName: "atlas", versionInUse: "b0"};

describe("install request", () => {
  it("confirms exactly the release, file and every SHA-256 that the dialog shows", () => {
    const shown = shownBuildOf(offered(build("cuda.zip")));
    const request = releaseInstallRequest(shown, true);
    expect(request).toEqual({release_id: "2", file_name: "cuda.zip", sha256: [digest, otherDigest], accept_unsigned: true, activate: true});
    const dialog = SafeHTML.render(installConfirmationMarkup(place, shown, ""));
    for (const confirmed of ["b2", "cuda.zip", "cudart.zip", "1.0 KB", "2.0 KB", ...request.sha256, "This build is not signed", "from b0 to b2"]) {
      expect(dialog).toContain(confirmed);
    }
  });

  it("accepts an unsigned build only when it was shown as unsigned", () => {
    expect(releaseInstallRequest(shownBuildOf(offered(build("cpu.zip", {signed: true}))), false).accept_unsigned).toBe(false);
  });

  it("treats a found release as unsigned unless the feed signed it", () => {
    const found = {release_id: "2", version: "b2", files: build("cuda.zip").files, trust: "github_checksum" as const, fallback: false, needs_choice: false};
    expect(shownBuildOfUpdate(found)).toMatchObject({fileName: "cuda.zip", signed: false});
    expect(shownBuildOfUpdate({...found, files: []})).toBeNull();
  });
});

describe("install from a link", () => {
  const source: BackendSource = {kind: "link", link_url: "https://example.com/llama.zip", include_prereleases: false, check_interval_hours: 24};

  it("confirms the SHA-256 that was shown, in the form that older routers know", () => {
    expect(linkInstallRequest({...source, link_sha256: digest}, false)).toEqual({sha256: [digest], activate: false});
    expect(SafeHTML.render(linkInstallMarkup(place, {...source, link_sha256: digest}))).toContain(digest);
  });

  it("confirms the link itself when nothing vouches for the file, and says so", () => {
    expect(linkInstallRequest(source, true)).toEqual({sha256: [], link_url: source.link_url, accept_unchecked: true, activate: true});
    const dialog = SafeHTML.render(linkInstallMarkup(place, source));
    expect(dialog).toContain("Nothing vouches for this file");
    expect(dialog).toContain("https://example.com/llama.zip");
    expect(dialog).toContain("Install unchecked file");
  });
});

describe("release selection", () => {
  it("starts with the recommended build of the found release", () => {
    expect(initialReleaseSelection(choices, "2")).toEqual({releaseID: "2", buildKey: "2/cuda.zip", activate: true});
  });

  it("does not carry a build over to a release that recommends nothing", () => {
    const selection = selectRelease(choices, initialReleaseSelection(choices, "2"), "1");
    expect(selection.buildKey).toBe("");
    expect(selectedBuild(choices, selection)).toBeNull();
  });

  it("never selects a build that cannot be installed", () => {
    const broken = {releases: [release("3", build("only.zip", {recommended: true, problem: "no SHA-256 is published"}))]};
    expect(initialReleaseSelection(broken, "").buildKey).toBe("");
    expect(selectedBuild(broken, {releaseID: "3", buildKey: "3/only.zip", activate: true})).toBeNull();
  });
});

describe("rolling builds", () => {
  const rocm = {...release("rolling", build("koboldcpp-linux-x64-rocm")), version: "rolling-2026-12-23-aaaaaaaa", published_at: "2026-12-23T13:29:23Z"};
  const withRolling = {...choices, rolling: [rocm]};

  it("stand next to the builds of every release, marked with their date", () => {
    for (const releaseID of ["2", "1"]) {
      expect(offeredBuilds(withRolling, releaseID).at(-1)).toMatchObject({rolling: true, build: {file_name: "koboldcpp-linux-x64-rocm"}});
    }
    const dialog = SafeHTML.render(releaseChoiceMarkup(place, withRolling, {releaseID: "1", buildKey: "rolling/koboldcpp-linux-x64-rocm", activate: true}, ""));
    expect(dialog).toContain("Rolling build");
    expect(dialog).toContain("rolling-2026-12-23-aaaaaaaa");
    expect(dialog).toMatch(/koboldcpp-linux-x64-rocm, file of/);
  });

  it("are preselected only when the router recommends or found them", () => {
    expect(initialReleaseSelection(withRolling, "2").buildKey).toBe("2/cuda.zip");
    expect(initialReleaseSelection(withRolling, "rolling")).toMatchObject({releaseID: "2", buildKey: "rolling/koboldcpp-linux-x64-rocm"});
  });

  it("are installed under their own release", () => {
    const selected = selectedBuild(withRolling, {releaseID: "1", buildKey: "rolling/koboldcpp-linux-x64-rocm", activate: true});
    expect(selected && releaseInstallRequest(shownBuildOf(selected), true)).toMatchObject({release_id: "rolling", file_name: "koboldcpp-linux-x64-rocm", accept_unsigned: true});
  });

  it("can be the only builds of a node", () => {
    const only = {releases: [], rolling: [rocm]};
    const selection = initialReleaseSelection(only, "");
    expect(selectedBuild(only, selection)?.release.release_id).toBe("rolling");
    expect(SafeHTML.render(releaseChoiceMarkup(place, only, selection, ""))).not.toContain("<select");
  });
});

describe("a build without its CUDA libraries", () => {
  const missing = {summary: "This build uses libcublas.so.12.", steps: ["Install the CUDA Toolkit: https://developer.nvidia.com/cuda-toolkit-archive. Then restart.", "Or use Upload."]};
  const incomplete = {releases: [release("4", build("cuda.zip", {missing_runtime: missing}))]};

  it("can be selected, but is never selected by itself", () => {
    expect(initialReleaseSelection(incomplete, "").buildKey).toBe("");
    expect(selectedBuild(incomplete, {releaseID: "4", buildKey: "4/cuda.zip", activate: true})).not.toBeNull();
  });

  it("explains every step before it can be installed anyway", () => {
    const choice = SafeHTML.render(releaseChoiceMarkup(place, incomplete, {releaseID: "4", buildKey: "4/cuda.zip", activate: true}, ""));
    expect(choice).toContain("Continue");
    expect(choice).not.toContain("Install unsigned build");
    const dialog = SafeHTML.render(missingRuntimeMarkup(place, shownBuildOf(offered(build("cuda.zip", {missing_runtime: missing}))), missing));
    expect(dialog).toContain("libcublas.so.12");
    expect(dialog).toContain(`href="https://developer.nvidia.com/cuda-toolkit-archive"`);
    expect(dialog).toContain("Or use Upload.");
    expect(dialog).toContain("Install anyway");
  });
});
