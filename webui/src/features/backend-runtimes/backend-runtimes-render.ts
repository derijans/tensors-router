import { emptyHTML, html } from "../../lib/safe-html";
import { renderStable } from "../../lib/stable-render";
import { state } from "../../state/app-state";
import type { BackendRuntimesResponse } from "../../types";
import { optionElement } from "../../ui/select";
import { mutedText } from "../../ui/text";
import { syncOperationControls } from "../shell/operations";
import { backendCardFrame, backendCardID, backendCardMarkup } from "./backend-card-view";
import { type BackendNodeOption, backendNodeOptions, updateIsAvailable } from "./backend-nodes-data";
import { backendRuntimesElements } from "./backend-runtimes-elements";
import { isRemoteNode, managementScope, selectedNodeName, uploadFor } from "./backend-runtimes-state";
import { failureNotice } from "./management-data";
import { failureMarkup, managementMarkup, noticeMarkup } from "./management-view";

export function renderBackendRuntimes(): void {
  const {overview, failure, loading} = state.backendRuntimes;
  renderNodePicker(backendNodeOptions(state.inventory));
  renderUpdateFlag();
  renderStable(backendRuntimesElements.status, html`
    ${failure ? failureMarkup(failureNotice(failure, selectedNodeName())) : emptyHTML}
    ${loading && !overview ? mutedText("Loading the backends…", "p") : emptyHTML}
    ${noticeMarkup(uploadsElsewhere())}
  `);
  backendRuntimesElements.management.hidden = overview === null;
  if (overview) {
    renderManagement(overview);
  }
  renderCards(overview);
  syncOperationControls(backendRuntimesElements.management);
  syncOperationControls(backendRuntimesElements.cards);
}

export function renderUpdateFlag(): void {
  backendRuntimesElements.updateFlag.hidden = !updateIsAvailable(Object.values(state.backendRuntimes.byNode));
}

function renderNodePicker(options: readonly BackendNodeOption[]): void {
  backendRuntimesElements.nodePicker.hidden = options.length === 0;
  renderStable(backendRuntimesElements.nodeSelect, html`${options.map(option => optionElement(option.nodeID, option.label))}`);
  backendRuntimesElements.nodeSelect.value = state.backendRuntimes.nodeID;
}

function renderManagement(overview: BackendRuntimesResponse): void {
  renderStable(backendRuntimesElements.management, managementMarkup({
    overview,
    isRemote: isRemoteNode(),
    notImported: state.backendRuntimes.notImported,
    error: state.backendRuntimes.actionErrors[managementScope] ?? ""
  }));
}

function renderCards(overview: BackendRuntimesResponse | null): void {
  const backends = overview?.backends ?? [];
  renderStable(backendRuntimesElements.cards, html`${backends.map(backendCardFrame)}`);
  if (!overview) {
    return;
  }
  const {nodeID, actionErrors, fullHistories} = state.backendRuntimes;
  for (const backend of backends) {
    const card = document.getElementById(backendCardID(backend.id));
    if (card) {
      renderStable(card, backendCardMarkup({
        management: overview.management,
        backend,
        upload: uploadFor(nodeID, backend.id),
        showsAllHistory: fullHistories.includes(backend.id),
        error: actionErrors[backend.id] ?? "",
        now: new Date()
      }));
    }
  }
}

function uploadsElsewhere(): string {
  const {nodeID, uploads} = state.backendRuntimes;
  const elsewhere = uploads.filter(upload => upload.nodeID !== nodeID);
  return elsewhere.length > 0 ? `Still uploading: ${elsewhere.map(upload => `${upload.fileName} to ${upload.nodeName}`).join(", ")}. Keep this page open.` : "";
}
