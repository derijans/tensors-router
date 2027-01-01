import { getBackendRuntimes } from "../../../api/backend-runtimes-api";
import { errorType } from "../../../api/client";
import { getBackendInstallProfiles } from "../../../api/nodes-api";
import { errorMessage } from "../../../lib/errors";
import { state } from "../../../state/app-state";
import type { BackendRuntimesResponse } from "../../../types";
import { adminTokenKeeper } from "../../admin-token/admin-token-prompt";
import { type BackendDialog, backendDialogShows, closeBackendDialog, openBackendDialog, renderBackendDialog } from "../../backend-runtimes/backend-runtimes-dialog";
import { openBackendRuntimesOf } from "../../backend-runtimes/backend-runtimes-navigation";
import { formText } from "../../backend-runtimes/form-values";
import { openSettingsForm } from "../../backend-runtimes/settings-dialog";
import { startBackendInstall } from "../nodes-actions";
import { type InstallOffer, failedOffer, offeredInstall, selectedProfile, settingsAccess, vllmBackendID } from "./vllm-install-data";
import { type VLLMInstallModel, loadingMarkup, vllmInstallMarkup } from "./vllm-install-view";

export async function openVLLMInstall(nodeID: string): Promise<void> {
  const replacesInstallation = hasInstallation(nodeID);
  const loading: BackendDialog = {content: loadingMarkup(nodeID, replacesInstallation)};
  openBackendDialog(loading);
  const [offer, overview] = await Promise.all([loadOffer(nodeID), loadOverview(nodeID)]);
  if (backendDialogShows(loading)) {
    showOffer({nodeID, replacesInstallation, offer, settings: settingsAccess(overview?.management), selectedID: ""}, overview);
  }
}

function showOffer(model: VLLMInstallModel, overview: BackendRuntimesResponse | undefined): void {
  const {nodeID, offer} = model;
  openBackendDialog({
    content: vllmInstallMarkup(model),
    submitLabel: "Starting the install…",
    changed: form => {
      model.selectedID = formText(new FormData(form), "profile");
      renderBackendDialog(vllmInstallMarkup(model));
    },
    clicked: button => {
      if (button.dataset.vllmSettings !== undefined && overview) {
        openSettingsForm({nodeID, overview, backendID: vllmBackendID, title: `vLLM install settings of ${nodeID}`, finished: () => openVLLMInstall(nodeID)});
      } else if (button.dataset.vllmOpenBackends !== undefined) {
        closeBackendDialog();
        openBackendRuntimesOf(nodeID);
      }
    },
    submit: () => startBackendInstall(nodeID, vllmBackendID, selectedProfile(offer, model.selectedID)?.id ?? "")
  });
}

function hasInstallation(nodeID: string): boolean {
  const backend = state.nodes.byNode[nodeID]?.snapshot?.backends.find(candidate => candidate.id === vllmBackendID);
  return backend?.lifecycle_state === "ready";
}

async function loadOffer(nodeID: string): Promise<InstallOffer> {
  try {
    return offeredInstall(await getBackendInstallProfiles(nodeID, vllmBackendID));
  } catch (error) {
    return failedOffer(errorType(error), errorMessage(error), nodeID);
  }
}

async function loadOverview(nodeID: string): Promise<BackendRuntimesResponse | undefined> {
  try {
    return await adminTokenKeeper.runWithoutAsking(adminToken => getBackendRuntimes({nodeID, adminToken}));
  } catch {
    return undefined;
  }
}
