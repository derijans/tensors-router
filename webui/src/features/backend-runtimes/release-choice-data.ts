import type { BackendBuildChoice, BackendFile, BackendInstallRequest, BackendMissingRuntime, BackendReleaseChoice, BackendReleasesResponse, BackendSource, FoundBackendRelease } from "../../types";

export interface ShownBuild {
  releaseID: string;
  version: string;
  publishedAt: string;
  label: string;
  fileName: string;
  files: readonly BackendFile[];
  signed: boolean;
  rolling: boolean;
  missingRuntime: BackendMissingRuntime | null;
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
    signed: found.trust === "signed",
    rolling: found.rolling ?? false,
    missingRuntime: null
  };
}

export function shownBuildOf(offered: OfferedBuild): ShownBuild {
  const {release, build, rolling} = offered;
  return {
    releaseID: release.release_id,
    version: release.version,
    publishedAt: release.published_at ?? "",
    label: build.label,
    fileName: build.file_name,
    files: build.files,
    signed: build.signed,
    rolling,
    missingRuntime: build.missing_runtime ?? null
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
  return shown.link_sha256
    ? {sha256: [shown.link_sha256], activate}
    : {sha256: [], link_url: shown.link_url ?? "", accept_unchecked: true, activate};
}

export interface OfferedBuild {
  key: string;
  release: BackendReleaseChoice;
  build: BackendBuildChoice;
  rolling: boolean;
}

export interface ReleaseSelection {
  releaseID: string;
  buildKey: string;
  activate: boolean;
}

export function offeredBuilds(choices: BackendReleasesResponse, releaseID: string): OfferedBuild[] {
  const regular = choices.releases.filter(release => release.release_id === releaseID);
  return [...buildsOf(regular, false), ...buildsOf(choices.rolling ?? [], true)];
}

export function initialReleaseSelection(choices: BackendReleasesResponse, preferredReleaseID: string): ReleaseSelection {
  const release = choices.releases.find(candidate => candidate.release_id === preferredReleaseID) ?? choices.releases[0];
  const releaseID = release?.release_id ?? "";
  const offered = offeredBuilds(choices, releaseID);
  const preferredRolling = offered.find(candidate => candidate.rolling && candidate.release.release_id === preferredReleaseID && !candidate.build.problem);
  return {releaseID, buildKey: preferredRolling?.key ?? preselectedKey(offered), activate: true};
}

export function selectRelease(choices: BackendReleasesResponse, selection: ReleaseSelection, releaseID: string): ReleaseSelection {
  return {...selection, releaseID, buildKey: preselectedKey(offeredBuilds(choices, releaseID))};
}

export function selectedBuild(choices: BackendReleasesResponse, selection: ReleaseSelection): OfferedBuild | null {
  return offeredBuilds(choices, selection.releaseID).find(offered => offered.key === selection.buildKey && !offered.build.problem) ?? null;
}

function buildsOf(releases: readonly BackendReleaseChoice[], rolling: boolean): OfferedBuild[] {
  return releases.flatMap(release => release.builds.map(build => ({key: `${release.release_id}/${build.file_name}`, release, build, rolling})));
}

function preselectedKey(offered: readonly OfferedBuild[]): string {
  const complete = offered.filter(({build}) => !build.problem && !build.missing_runtime);
  const recommended = complete.find(({build}) => build.recommended);
  return (recommended ?? (complete.length === 1 ? complete[0] : undefined))?.key ?? "";
}
