import type { BackendBuildChoice, BackendFile, BackendInstallRequest, BackendReleaseChoice, BackendSource, FoundBackendRelease } from "../../types";

export interface ShownBuild {
  releaseID: string;
  version: string;
  publishedAt: string;
  label: string;
  fileName: string;
  files: readonly BackendFile[];
  signed: boolean;
}

export function shownBuildOfUpdate(found: FoundBackendRelease): ShownBuild | null {
  const program = found.files[0];
  if (!program) {
    return null;
  }
  return {
    releaseID: found.release_id,
    version: found.version,
    publishedAt: found.published_at ?? "",
    label: found.build ?? "",
    fileName: program.name,
    files: found.files,
    signed: found.trust === "signed"
  };
}

export function shownBuildOfRelease(release: BackendReleaseChoice, build: BackendBuildChoice): ShownBuild {
  return {
    releaseID: release.release_id,
    version: release.version,
    publishedAt: release.published_at ?? "",
    label: build.label,
    fileName: build.file_name,
    files: build.files,
    signed: build.signed
  };
}

export function releaseInstallRequest(shown: ShownBuild, activate: boolean): BackendInstallRequest {
  return {
    release_id: shown.releaseID,
    file_name: shown.fileName,
    sha256: shown.files.map(file => file.sha256),
    accept_unsigned: !shown.signed,
    activate
  };
}

export function linkInstallRequest(shown: BackendSource, activate: boolean): BackendInstallRequest {
  return {sha256: [shown.link_sha256 ?? ""], activate};
}

export interface ReleaseSelection {
  releaseID: string;
  fileName: string;
  activate: boolean;
}

export interface SelectedBuild {
  release: BackendReleaseChoice;
  build: BackendBuildChoice | undefined;
}

export function initialReleaseSelection(releases: readonly BackendReleaseChoice[], preferredReleaseID: string): ReleaseSelection {
  const release = releases.find(candidate => candidate.release_id === preferredReleaseID) ?? releases[0];
  return {releaseID: release?.release_id ?? "", fileName: preselectedFileName(release), activate: true};
}

export function selectRelease(releases: readonly BackendReleaseChoice[], selection: ReleaseSelection, releaseID: string): ReleaseSelection {
  return {...selection, releaseID, fileName: preselectedFileName(releases.find(release => release.release_id === releaseID))};
}

export function selectedBuild(releases: readonly BackendReleaseChoice[], selection: ReleaseSelection): SelectedBuild | null {
  const release = releases.find(candidate => candidate.release_id === selection.releaseID);
  if (!release) {
    return null;
  }
  return {release, build: release.builds.find(build => build.file_name === selection.fileName && !build.problem)};
}

function preselectedFileName(release: BackendReleaseChoice | undefined): string {
  const installable = release?.builds.filter(build => !build.problem) ?? [];
  const recommended = installable.find(build => build.recommended);
  return (recommended ?? (installable.length === 1 ? installable[0] : undefined))?.file_name ?? "";
}
