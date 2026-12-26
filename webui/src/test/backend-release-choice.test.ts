import { describe, expect, it } from "vitest";
import { initialReleaseSelection, linkInstallRequest, releaseInstallRequest, selectRelease, selectedBuild, shownBuildOfRelease, shownBuildOfUpdate } from "../features/backend-runtimes/release-choice-data";
import { installConfirmationMarkup } from "../features/backend-runtimes/release-choice-view";
import { SafeHTML } from "../lib/safe-html";
import type { BackendBuildChoice, BackendReleaseChoice } from "../types";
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

const releases: BackendReleaseChoice[] = [
  {release_id: "2", version: "b2", prerelease: false, builds: [build("cpu.zip", {signed: true}), build("cuda.zip", {recommended: true})]},
  {release_id: "1", version: "b1", prerelease: false, builds: [build("old-a.zip"), build("old-b.zip")]}
];

const [newest] = releases as [BackendReleaseChoice];
const [signedBuild, unsignedBuild] = newest.builds as [BackendBuildChoice, BackendBuildChoice];

describe("install request", () => {
  it("confirms exactly the release, file and every SHA-256 that the dialog shows", () => {
    const shown = shownBuildOfRelease(newest, unsignedBuild);
    const request = releaseInstallRequest(shown, true);
    expect(request).toEqual({release_id: "2", file_name: "cuda.zip", sha256: [digest, otherDigest], accept_unsigned: true, activate: true});
    const dialog = SafeHTML.render(installConfirmationMarkup({backendName: "llama.cpp", nodeName: "atlas", versionInUse: "b0"}, shown, ""));
    for (const confirmed of ["b2", "cuda.zip", "cudart.zip", "1.0 KB", "2.0 KB", ...request.sha256, "This build is not signed", "from b0 to b2"]) {
      expect(dialog).toContain(confirmed);
    }
  });

  it("accepts an unsigned build only when it was shown as unsigned", () => {
    expect(releaseInstallRequest(shownBuildOfRelease(newest, signedBuild), false).accept_unsigned).toBe(false);
  });

  it("treats a found release as unsigned unless the feed signed it", () => {
    const found = {release_id: "2", version: "b2", files: unsignedBuild.files, trust: "github_checksum" as const, fallback: false, needs_choice: false};
    expect(shownBuildOfUpdate(found)).toMatchObject({fileName: "cuda.zip", signed: false});
    expect(shownBuildOfUpdate({...found, files: []})).toBeNull();
  });

  it("confirms a link with the SHA-256 that was shown", () => {
    expect(linkInstallRequest({kind: "link", include_prereleases: false, check_interval_hours: 24, link_sha256: digest}, false)).toEqual({sha256: [digest], activate: false});
  });
});

describe("release selection", () => {
  it("starts with the recommended build of the found release", () => {
    expect(initialReleaseSelection(releases, "2")).toEqual({releaseID: "2", fileName: "cuda.zip", activate: true});
  });

  it("does not carry a file name over to a release that recommends nothing", () => {
    const selection = selectRelease(releases, initialReleaseSelection(releases, "2"), "1");
    expect(selection.fileName).toBe("");
    expect(selectedBuild(releases, selection)?.build).toBeUndefined();
  });

  it("never selects a build that cannot be installed", () => {
    const broken: BackendReleaseChoice[] = [{release_id: "3", version: "b3", prerelease: false, builds: [build("only.zip", {recommended: true, problem: "no SHA-256 is published"})]}];
    expect(initialReleaseSelection(broken, "").fileName).toBe("");
    expect(selectedBuild(broken, {releaseID: "3", fileName: "only.zip", activate: true})?.build).toBeUndefined();
  });
});
