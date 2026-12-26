import { cancelBackendOperation, requireUploadAdmission, uploadBackend } from "../../api/backend-runtimes-api";
import { errorType } from "../../api/client";
import { UploadAbortedError } from "../../api/upload-client";
import { errorMessage } from "../../lib/errors";
import { state } from "../../state/app-state";
import type { RunningBackendUpload } from "../../types";
import { renderBackendRuntimes } from "./backend-runtimes-render";
import { type ShownBackend, asAdmin } from "./backend-runtimes-state";
import { runningUpload } from "./backend-uploads-data";

export interface UploadFormValues {
  file: File;
  label: string;
  sha256: string;
}

const uploadAborts = new Map<number, AbortController>();
let lastUploadID = 0;

export async function startUpload(target: ShownBackend, values: UploadFormValues, reload: () => Promise<void>): Promise<void> {
  await asAdmin(target.nodeID, admin => requireUploadAdmission(admin, target.backend.id));
  void transfer(target, values, reload);
  await reload();
}

export async function cancelUpload(target: ShownBackend): Promise<void> {
  const {nodeID, backend} = target;
  const upload = runningUpload(state.backendRuntimes.uploads, nodeID, backend.id);
  if (!upload) {
    return;
  }
  try {
    if (backend.operation?.state === "running" && backend.operation.step === "receiving") {
      await asAdmin(nodeID, admin => cancelBackendOperation(admin, backend.id));
    }
  } finally {
    uploadAborts.get(upload.id)?.abort();
  }
}

export function cancelAllUploads(): void {
  uploadAborts.forEach(abort => abort.abort());
}

function isCancellation(error: unknown): boolean {
  return error instanceof UploadAbortedError || errorType(error) === "backend_operation_cancelled";
}

async function transfer(target: ShownBackend, values: UploadFormValues, reload: () => Promise<void>): Promise<void> {
  const {nodeID, backend} = target;
  const abort = new AbortController();
  const upload: RunningBackendUpload = {id: ++lastUploadID, nodeID, nodeName: target.nodeName, backendID: backend.id, fileName: values.file.name, sentBytes: 0, totalBytes: values.file.size};
  uploadAborts.set(upload.id, abort);
  state.backendRuntimes.uploads.push(upload);
  renderBackendRuntimes();
  let failure = "";
  try {
    await asAdmin(nodeID, admin => uploadBackend(admin, backend.id, {
      ...values,
      signal: abort.signal,
      onProgress: sentBytes => {
        upload.sentBytes = Math.min(sentBytes, upload.totalBytes);
        renderBackendRuntimes();
      }
    }));
  } catch (error) {
    failure = isCancellation(error) ? "" : errorMessage(error);
  }
  uploadAborts.delete(upload.id);
  state.backendRuntimes.uploads = state.backendRuntimes.uploads.filter(running => running.id !== upload.id);
  if (failure && state.backendRuntimes.nodeID === nodeID) {
    state.backendRuntimes.actionErrors[backend.id] = failure;
  }
  renderBackendRuntimes();
  await reload();
}
