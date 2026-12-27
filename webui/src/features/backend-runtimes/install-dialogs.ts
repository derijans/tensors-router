import { getBackendReleases, installBackend } from "../../api/backend-runtimes-api";
import type { BackendInstallRequest, BackendReleasesResponse } from "../../types";
import { openBackendDialog, renderBackendDialog } from "./backend-runtimes-dialog";
import { loadBackendRuntimes } from "./backend-runtimes";
import { type ShownBackend, asAdmin, shownBackend } from "./backend-runtimes-state";
import { versionInUse } from "./backend-status-data";
import { runBackendTask } from "./backend-task";
import { formChecked, formText } from "./form-values";
import { linkInstallMarkup } from "./link-install-view";
import { missingRuntimeMarkup } from "./missing-runtime-view";
import { type ReleaseSelection, type ShownBuild, initialReleaseSelection, linkInstallRequest, releaseInstallRequest, selectRelease, selectedBuild, shownBuildOf, shownBuildOfUpdate } from "./release-choice-data";
import { type InstallPlace, installConfirmationMarkup, releaseChoiceMarkup } from "./release-choice-view";

const startingInstall = "Starting the install…";

export function openUpdateInstall(backendID: string): void {
  const target = shownBackend(backendID);
  const {found} = target.backend.update;
  const shown = found ? shownBuildOfUpdate(found) : null;
  if (!shown) {
    return;
  }
  openBackendDialog({
    content: installConfirmationMarkup(installPlace(target), shown, found?.reason ?? ""),
    submitLabel: startingInstall,
    submit: () => install(target, releaseInstallRequest(shown, true))
  });
}

export function openLinkInstall(backendID: string): void {
  const target = shownBackend(backendID);
  const {source} = target.backend;
  openBackendDialog({
    content: linkInstallMarkup(installPlace(target), source),
    submitLabel: startingInstall,
    submit: form => install(target, linkInstallRequest(source, formChecked(new FormData(form), "activate")))
  });
}

export function openReleaseChoice(backendID: string): Promise<void> {
  const target = shownBackend(backendID);
  return runBackendTask({scope: backendID, label: "Loading the releases…", reload: false, task: async () => {
    showReleaseChoice(target, await asAdmin(target.nodeID, admin => getBackendReleases(admin, backendID)));
  }});
}

function showReleaseChoice(target: ShownBackend, choices: BackendReleasesResponse): void {
  const place = installPlace(target);
  const {found, state: updateState} = target.backend.update;
  const reason = updateState === "needs_choice" ? found?.reason ?? "" : "";
  let selection = initialReleaseSelection(choices, found?.release_id ?? "");
  const content = (): ReturnType<typeof releaseChoiceMarkup> => releaseChoiceMarkup(place, choices, selection, reason);
  openBackendDialog({
    content: content(),
    submitLabel: startingInstall,
    changed: form => {
      selection = changedSelection(choices, selection, new FormData(form));
      renderBackendDialog(content());
    },
    submit: async () => {
      const selected = selectedBuild(choices, selection);
      if (selected) {
        await installOrExplain(target, shownBuildOf(selected), selection.activate);
      }
    }
  });
}

async function installOrExplain(target: ShownBackend, shown: ShownBuild, activate: boolean): Promise<void> {
  const request = releaseInstallRequest(shown, activate);
  if (!shown.missingRuntime) {
    await install(target, request);
    return;
  }
  openBackendDialog({
    content: missingRuntimeMarkup(installPlace(target), shown, shown.missingRuntime),
    submitLabel: startingInstall,
    submit: () => install(target, request)
  });
}

function changedSelection(choices: BackendReleasesResponse, selection: ReleaseSelection, values: FormData): ReleaseSelection {
  const releaseID = values.has("release") ? formText(values, "release") : selection.releaseID;
  const activate = formChecked(values, "activate");
  return releaseID === selection.releaseID
    ? {releaseID, activate, buildKey: formText(values, "build")}
    : {...selectRelease(choices, selection, releaseID), activate};
}

async function install(target: ShownBackend, request: BackendInstallRequest): Promise<void> {
  await asAdmin(target.nodeID, admin => installBackend(admin, target.backend.id, request));
  await loadBackendRuntimes();
}

function installPlace(target: ShownBackend): InstallPlace {
  return {backendName: target.backend.display_name, nodeName: target.nodeName, versionInUse: versionInUse(target.backend)};
}
