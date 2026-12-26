import { activateBackend, cancelBackendOperation, changeBackendManagement, checkBackendUpdate, deleteBackendFiles } from "../../api/backend-runtimes-api";
import { formatBytes } from "../../lib/format-bytes";
import { html } from "../../lib/safe-html";
import { state } from "../../state/app-state";
import type { BackendInstallation, BackendManagementAction, BackendRuntimesResponse } from "../../types";
import { type ActionConfirmation, confirmAction } from "../shell/dialogs";
import { backendInterruptGroup } from "./backend-button-view";
import { loadBackendRuntimes } from "./backend-runtimes";
import { renderBackendRuntimes } from "./backend-runtimes-render";
import { type ShownBackend, asAdmin, managementScope, selectedNodeName, shownBackend } from "./backend-runtimes-state";
import { installationName, trustLabel, versionInUse } from "./backend-status-data";
import { runBackendTask } from "./backend-task";
import { cancelUpload } from "./backend-uploads";
import { fileValuesMarkup, firstImportMarkup } from "./management-view";
import { switchText } from "./release-choice-view";

const managementLabels: Record<BackendManagementAction, string> = {
  enable: "Turning backend management on…",
  disable: "Turning backend management off…",
  import_again: "Importing config.yaml…"
};

export async function changeManagement(action: BackendManagementAction): Promise<void> {
  const {nodeID, overview} = state.backendRuntimes;
  if (!overview) {
    return;
  }
  await runBackendTask({scope: managementScope, label: managementLabels[action], task: async () => {
    if (!await confirmAction(managementConfirmation(action, overview, selectedNodeName()))) {
      return;
    }
    const answer = await asAdmin(nodeID, target => changeBackendManagement(target, action));
    if (state.backendRuntimes.nodeID === nodeID) {
      state.backendRuntimes.notImported = answer.not_imported;
    }
  }});
}

function managementConfirmation(action: BackendManagementAction, overview: BackendRuntimesResponse, nodeName: string): ActionConfirmation {
  switch (action) {
    case "enable":
      return overview.management.reason === "never_enabled"
        ? {title: `Turn on backend management for ${nodeName}?`, message: "These values are copied from config.yaml to the database of this node. config.yaml is not changed.", details: firstImportMarkup(overview), confirmLabel: "Turn on"}
        : {title: `Turn on backend management for ${nodeName}?`, message: "The settings, sources and versions stored in the database apply again. Nothing is imported from config.yaml.", details: html``, confirmLabel: "Turn on"};
    case "disable":
      return {title: `Turn off backend management for ${nodeName}?`, message: "The binaries and settings from config.yaml apply from the next backend start. Installed backends and stored settings are kept.", details: fileValuesMarkup(overview.settings), confirmLabel: "Turn off", danger: true};
    case "import_again":
      return {title: "Import config.yaml again?", message: "config.yaml is read now. Its settings and sources replace the stored ones. Installed backends and their history stay.", details: fileValuesMarkup(overview.settings), confirmLabel: "Import", danger: true};
  }
}

export function checkForUpdate(backendID: string): Promise<void> {
  const {nodeID} = shownBackend(backendID);
  return runBackendTask({scope: backendID, label: "Checking for an update…", task: async () => {
    await asAdmin(nodeID, target => checkBackendUpdate(target, backendID));
  }});
}

export function useInstallation(backendID: string, installationID: string): Promise<void> {
  const shown = shownBackend(backendID);
  const installation = shownInstallation(shown, installationID);
  return runBackendTask({scope: backendID, label: "Switching the version…", task: async () => {
    const place = {backendName: shown.backend.display_name, nodeName: shown.nodeName, versionInUse: versionInUse(shown.backend)};
    const confirmed = await confirmAction({
      title: `Use ${place.backendName} ${installationName(installation)}?`,
      message: switchText(place, installationName(installation)),
      details: html`<p>Trust: ${trustLabel(installation.trust).label}</p>`,
      confirmLabel: "Use this version"
    });
    if (confirmed) {
      await asAdmin(shown.nodeID, target => activateBackend(target, backendID, installationID));
    }
  }});
}

export function deleteInstallationFiles(backendID: string, installationID: string): Promise<void> {
  const shown = shownBackend(backendID);
  const installation = shownInstallation(shown, installationID);
  return runBackendTask({scope: backendID, label: "Deleting the files…", task: async () => {
    const confirmed = await confirmAction({
      title: `Delete the files of ${shown.backend.display_name} ${installationName(installation)}?`,
      message: `${formatBytes(installation.size_bytes)} are deleted from ${shown.nodeName}. This cannot be undone.`,
      details: html`<p>The record stays in the history. To use this version again, install it again.</p>`,
      confirmLabel: "Delete files",
      danger: true
    });
    if (confirmed) {
      await asAdmin(shown.nodeID, target => deleteBackendFiles(target, backendID, installationID));
    }
  }});
}

export function cancelOperation(backendID: string): Promise<void> {
  const {nodeID} = shownBackend(backendID);
  return runBackendTask({scope: backendID, group: backendInterruptGroup, label: "Cancelling…", task: async () => {
    await asAdmin(nodeID, target => cancelBackendOperation(target, backendID));
  }});
}

export function cancelRunningUpload(backendID: string): Promise<void> {
  const target = shownBackend(backendID);
  return runBackendTask({scope: backendID, group: backendInterruptGroup, label: "Cancelling the upload…", task: () => cancelUpload(target)});
}

export function enterAdminToken(): Promise<void> {
  return runBackendTask({scope: managementScope, reload: false, label: "Loading the backends…", task: () => asAdmin(state.backendRuntimes.nodeID, async () => {
    await loadBackendRuntimes();
    const {failure} = state.backendRuntimes;
    if (failure) {
      throw Object.assign(new Error(failure.message), {data: {error: failure}});
    }
  })});
}

export function toggleHistory(backendID: string): void {
  const {fullHistories} = state.backendRuntimes;
  state.backendRuntimes.fullHistories = fullHistories.includes(backendID) ? fullHistories.filter(id => id !== backendID) : [...fullHistories, backendID];
  renderBackendRuntimes();
}

export function shownInstallation(shown: ShownBackend, installationID: string): BackendInstallation {
  const installation = shown.backend.installations.find(candidate => candidate.id === installationID);
  if (!installation) {
    throw new Error("This version is not in the history any more.");
  }
  return installation;
}
