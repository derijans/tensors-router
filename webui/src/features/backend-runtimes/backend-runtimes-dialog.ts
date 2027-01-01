import { closestElement, elementTarget } from "../../lib/dom";
import { errorMessage } from "../../lib/errors";
import { type SafeHTML, emptyHTML } from "../../lib/safe-html";
import { renderStable } from "../../lib/stable-render";
import { showStatus } from "../../ui/status-line";
import { runOperation, syncOperationControls } from "../shell/operations";
import { ActionAbandonedError } from "../admin-token/admin-token-keeper";
import { backendsGroup } from "./backend-button-view";
import { backendRuntimesElements } from "./backend-runtimes-elements";
import { focusFirstPossible, returnFocus } from "./focus-return";

const {dialog, dialogBody, dialogStatus} = backendRuntimesElements;

export interface BackendDialog {
  content: SafeHTML;
  submitLabel?: string;
  submit?: (form: HTMLFormElement, submitter: HTMLElement | null) => Promise<void>;
  changed?: (form: HTMLFormElement) => void;
  clicked?: (button: HTMLButtonElement) => void;
  failed?: (message: string) => boolean;
}

let openDialog: BackendDialog | null = null;

export function openBackendDialog(content: BackendDialog): void {
  openDialog = content;
  renderBackendDialog(content.content);
  showStatus(dialogStatus, "", false);
  if (!dialog.open) {
    dialog.showModal();
  }
}

export function backendDialogShows(content: BackendDialog): boolean {
  return openDialog === content;
}

export function renderBackendDialog(content: SafeHTML): void {
  renderStable(dialogBody, content);
  syncOperationControls(dialogBody);
}

export function closeBackendDialog(): void {
  openDialog = null;
  dialog.close();
  renderStable(dialogBody, emptyHTML);
  returnFocus();
}

export function bindBackendDialog(): void {
  dialog.addEventListener("cancel", event => {
    if (event.target === dialog) {
      event.preventDefault();
      closeBackendDialog();
    }
  });
  dialog.addEventListener("submit", event => {
    const form = elementTarget(event)?.closest("form");
    if (form) {
      event.preventDefault();
      void submitDialog(form, event.submitter);
    }
  });
  dialog.addEventListener("change", event => {
    const form = elementTarget(event)?.closest("form");
    if (form) {
      openDialog?.changed?.(form);
    }
  });
  dialog.addEventListener("click", event => {
    const button = closestElement(event.target, "button", HTMLButtonElement);
    if (button?.dataset.backendDialogClose !== undefined) {
      closeBackendDialog();
    } else if (button) {
      openDialog?.clicked?.(button);
    }
  });
}

async function submitDialog(form: HTMLFormElement, submitter: HTMLElement | null): Promise<void> {
  const submitted = openDialog;
  if (!submitted?.submit) {
    return;
  }
  const {submit, submitLabel = "Saving…", failed} = submitted;
  showStatus(dialogStatus, submitLabel, false);
  let failure = "";
  const succeeded = await runOperation({key: "backend-dialog", group: backendsGroup, label: submitLabel, task: async () => {
    try {
      await submit(form, submitter);
      return true;
    } catch (error) {
      failure = error instanceof ActionAbandonedError ? "" : errorMessage(error);
      return false;
    }
  }});
  if (openDialog !== submitted) {
    return;
  }
  if (succeeded) {
    closeBackendDialog();
    return;
  }
  showStatus(dialogStatus, failed?.(failure) ? "" : failure, true);
  focusFirstPossible([submitter?.id ?? ""]);
}
