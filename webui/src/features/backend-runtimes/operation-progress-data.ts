import type { BackendOperation, Tone } from "../../types";
import { lookupOr } from "../../lib/collections";
import { formatBytes } from "../../lib/format-bytes";
import { formatTimeAgo } from "../../lib/format-time";

const stepLabels: Record<string, string> = {
  receiving: "Receiving the files",
  unpacking: "Unpacking",
  checking_program: "Checking the program",
  hashing: "Calculating the SHA-256 of the files",
  finishing: "Moving the files to their folder",
  recording: "Recording the installation",
  cleaning_up: "Cleaning up",
  verifying: "Checking the files",
  test_start: "Starting the program as a test",
  waiting_for_idle: "Waiting for running requests to finish",
  replacing: "Replacing the backend",
  deleting: "Deleting the files"
};

const actionLabels: Record<string, string> = {
  install: "Install",
  activate: "Switch version",
  delete_files: "Delete files",
  record_existing: "Record existing file",
  check_files: "Check files",
  change_source: "Change source",
  apply_settings: "Apply settings"
};

const resultTones: Record<string, Tone> = {
  running: "info",
  succeeded: "success",
  failed: "danger",
  cancelled: "warning"
};

export function actionLabel(action: string): string {
  return lookupOr(actionLabels, action, action);
}

export function resultTone(result: string): Tone {
  return lookupOr(resultTones, result, "neutral");
}

export interface TransferProgress {
  completed: number;
  total: number;
  label: string;
}

export function transferProgress(completed: number, total: number): TransferProgress {
  if (total <= 0) {
    return {completed, total: 0, label: `${formatBytes(completed)} received`};
  }
  const percent = Math.floor((Math.min(completed, total) / total) * 100);
  return {completed: percent, total: 100, label: `${formatBytes(completed)} of ${formatBytes(total)} (${percent}%)`};
}

export type OperationSummary =
  | {kind: "running"; title: string; step: string; transfer: TransferProgress | null; cancellable: boolean}
  | {kind: "finished"; title: string; tone: Tone; note: string; error: string};

export function operationSummary(operation: BackendOperation, now: Date): OperationSummary {
  const title = actionLabel(operation.action);
  if (operation.state === "running") {
    return {
      kind: "running",
      title,
      step: operation.step ? lookupOr(stepLabels, operation.step, operation.step) : "Starting",
      transfer: operation.step === "receiving" ? transferProgress(operation.received_bytes, operation.expected_bytes) : null,
      cancellable: operation.cancellable
    };
  }
  const finished = operation.finished_at ? ` ${formatTimeAgo(operation.finished_at, now)}` : "";
  return {kind: "finished", title: `${title}: ${operation.state}${finished}`, tone: resultTone(operation.state), note: operation.note ?? "", error: operation.error ?? ""};
}
