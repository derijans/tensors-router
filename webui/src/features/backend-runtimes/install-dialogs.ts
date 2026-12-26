import { getBackendReleases, installBackend } from "../../api/backend-runtimes-api";
import type { BackendInstallRequest, BackendReleaseChoice } from "../../types";
import { openBackendDialog, renderBackendDialog } from "./backend-runtimes-dialog";
import { loadBackendRuntimes } from "./backend-runtimes";
import { type ShownBackend, asAdmin, shownBackend } from "./backend-runtimes-state";
import { versionInUse } from "./backend-status-data";
import { runBackendTask } from "./backend-task";
import { formChecked, formText } from "./form-values";
import { type ReleaseSelection, initialReleaseSelection, linkInstallRequest, releaseInstallRequest, selectRelease, selectedBuild, shownBuildOfRelease, shownBuildOfUpdate } from "./release-choice-data";
import { type InstallPlace, installConfirmationMarkup, linkInstallMarkup, releaseChoiceMarkup } from "./release-choice-view";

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
    const {releases} = await asAdmin(target.nodeID, admin => getBackendReleases(admin, backendID));
    showReleaseChoice(target, releases);
  }});
}

function showReleaseChoice(target: ShownBackend, releases: readonly BackendReleaseChoice[]): void {
  const place = installPlace(target);
  const {found, state: updateState} = target.backend.update;
  const reason = updateState === "needs_choice" ? found?.reason ?? "" : "";
  let selection = initialReleaseSelection(releases, found?.release_id ?? "");
  const content = (): ReturnType<typeof releaseChoiceMarkup> => releaseChoiceMarkup(place, releases, selection, reason);
  openBackendDialog({
    content: content(),
    submitLabel: startingInstall,
    changed: form => {
      selection = changedSelection(releases, selection, new FormData(form));
      renderBackendDialog(content());
    },
    submit: async () => {
      const selected = selectedBuild(releases, selection);
      if (selected?.build) {
        await install(target, releaseInstallRequest(shownBuildOfRelease(selected.release, selected.build), selection.activate));
      }
    }
  });
}

function changedSelection(releases: readonly BackendReleaseChoice[], selection: ReleaseSelection, values: FormData): ReleaseSelection {
  const releaseID = formText(values, "release");
  const activate = formChecked(values, "activate");
  return releaseID === selection.releaseID
    ? {releaseID, activate, fileName: formText(values, "build")}
    : {...selectRelease(releases, selection, releaseID), activate};
}

async function install(target: ShownBackend, request: BackendInstallRequest): Promise<void> {
  await asAdmin(target.nodeID, admin => installBackend(admin, target.backend.id, request));
  await loadBackendRuntimes();
}

function installPlace(target: ShownBackend): InstallPlace {
  return {backendName: target.backend.display_name, nodeName: target.nodeName, versionInUse: versionInUse(target.backend)};
}
