import { closestElement } from "../../lib/dom";
import { onTabActivation } from "../shell/navigation";
import { type BackendActionName, isBackendActionName } from "./backend-button-view";
import { selectBackendNode, setBackendRuntimesActive } from "./backend-runtimes";
import { cancelOperation, cancelRunningUpload, changeManagement, checkForUpdate, deleteInstallationFiles, enterAdminToken, toggleHistory, useInstallation } from "./backend-runtimes-actions";
import { bindBackendDialog } from "./backend-runtimes-dialog";
import { backendRuntimesElements } from "./backend-runtimes-elements";
import { backendRuntimesTab } from "./backend-runtimes-navigation";
import { rememberTrigger } from "./focus-return";
import { openActivity, openInstallationDetails } from "./history-dialogs";
import { openLinkInstall, openReleaseChoice, openUpdateInstall } from "./install-dialogs";
import { openBackendSettings, openGeneralSettings } from "./settings-dialog";
import { openSourceDialog } from "./source-dialog";
import { openUploadDialog } from "./upload-form";

type ActionHandler = (backendID: string, installationID: string) => unknown;

const actionHandlers: Record<BackendActionName, ActionHandler> = {
  "enable": () => changeManagement("enable"),
  "disable": () => changeManagement("disable"),
  "import-again": () => changeManagement("import_again"),
  "general-settings": openGeneralSettings,
  "enter-token": enterAdminToken,
  "install-update": openUpdateInstall,
  "install-link": openLinkInstall,
  "choose-release": openReleaseChoice,
  "check": checkForUpdate,
  "upload": openUploadDialog,
  "settings": openBackendSettings,
  "source": openSourceDialog,
  "events": openActivity,
  "toggle-history": toggleHistory,
  "use": useInstallation,
  "delete-files": deleteInstallationFiles,
  "details": openInstallationDetails,
  "cancel-operation": cancelOperation,
  "cancel-upload": cancelRunningUpload
};

export function bindBackendRuntimes(): void {
  onTabActivation(tab => setBackendRuntimesActive(tab === backendRuntimesTab));
  backendRuntimesElements.nodeSelect.addEventListener("change", () => void selectBackendNode(backendRuntimesElements.nodeSelect.value));
  for (const container of [backendRuntimesElements.status, backendRuntimesElements.management, backendRuntimesElements.cards]) {
    container.addEventListener("click", handleActionClick);
  }
  bindBackendDialog();
}

function handleActionClick(event: Event): void {
  const button = closestElement(event.target, "[data-backend-action]", HTMLButtonElement);
  const action = button?.dataset.backendAction;
  if (button && isBackendActionName(action)) {
    rememberTrigger(button);
    actionHandlers[action](button.dataset.backendId ?? "", button.dataset.installationId ?? "");
  }
}
