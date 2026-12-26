import { csrfHeaders, failureFromResponse, parseResponse } from "./client";

export interface UploadTransfer {
  path: string;
  file: Blob;
  headers: Readonly<Record<string, string>>;
  signal?: AbortSignal;
  onProgress?: (sentBytes: number, totalBytes: number) => void;
}

export class UploadAbortedError extends Error {
  constructor() {
    super("The upload was cancelled.");
  }
}

export function uploadFile<T>(transfer: UploadTransfer): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    if (transfer.signal?.aborted) {
      reject(new UploadAbortedError());
      return;
    }
    const request = new XMLHttpRequest();
    const abort = (): void => request.abort();
    request.open("PUT", transfer.path);
    for (const [name, value] of Object.entries({...csrfHeaders(), "Content-Type": "application/octet-stream", ...transfer.headers})) {
      request.setRequestHeader(name, value);
    }
    request.upload.addEventListener("progress", event => transfer.onProgress?.(event.loaded, event.total));
    request.addEventListener("load", () => {
      if (request.status >= 200 && request.status < 300) {
        resolve(parseResponse(request.responseText) as T);
        return;
      }
      reject(failureFromResponse(request.responseText, request.statusText));
    });
    request.addEventListener("error", () => reject(new Error("The connection ended before the upload was finished.")));
    request.addEventListener("abort", () => reject(new UploadAbortedError()));
    request.addEventListener("loadend", () => transfer.signal?.removeEventListener("abort", abort));
    transfer.signal?.addEventListener("abort", abort);
    request.send(transfer.file);
  });
}
