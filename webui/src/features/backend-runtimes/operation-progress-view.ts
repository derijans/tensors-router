import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import type { BackendFile, BackendOperation } from "../../types";
import { badge } from "../../ui/badge";
import { indeterminateProgress, progressBar } from "../../ui/progress";
import { errorAlert, mutedText } from "../../ui/text";
import { backendButton } from "./backend-button-view";
import { filesMarkup } from "./backend-files-view";
import { type TransferProgress, operationSummary, transferProgress } from "./operation-progress-data";

export interface ShownUpload {
  fileName: string;
  sentBytes: number;
  totalBytes: number;
}

export function uploadProgressMarkup(backendID: string, upload: ShownUpload): SafeHTML {
  const sent = transferProgress(upload.sentBytes, upload.totalBytes);
  return runningMarkup(`Upload ${upload.fileName}`, sent.completed < sent.total ? "Sending the file. Keep this page open" : "Waiting for the router", sent, backendButton({action: "cancel-upload", label: "Cancel", backendID}));
}

export function operationMarkup(operation: BackendOperation, now: Date): SafeHTML {
  const summary = operationSummary(operation, now);
  if (summary.kind === "running") {
    const cancel = summary.cancellable ? backendButton({action: "cancel-operation", label: "Cancel", backendID: operation.backend_id}) : emptyHTML;
    return runningMarkup(summary.title, summary.step, summary.transfer, cancel);
  }
  return html`
    <section class="backend-operation" aria-label="Last action">
      <p>${badge(summary.title, summary.tone)}</p>
      ${summary.note ? html`<p>${summary.note}</p>` : emptyHTML}
      ${summary.error ? errorAlert(summary.error, "backend-error") : emptyHTML}
      ${operation.state === "succeeded" ? receivedFiles(operation.files) : emptyHTML}
    </section>
  `;
}

function receivedFiles(files: readonly BackendFile[]): SafeHTML {
  return files.length > 0 ? filesMarkup(files) : emptyHTML;
}

function runningMarkup(title: string, step: string, transfer: TransferProgress | null, cancel: SafeHTML): SafeHTML {
  const label = {"aria-label": `${title} progress`};
  return html`
    <section class="backend-operation" aria-label="Running action">
      <div class="backend-operation-head"><strong>${title}</strong>${cancel}</div>
      ${transfer && transfer.total > 0 ? progressBar(transfer.completed, transfer.total, label) : indeterminateProgress(label)}
      <p role="status">${step}</p>
      ${transfer ? mutedText(transfer.label, "p") : emptyHTML}
    </section>
  `;
}
