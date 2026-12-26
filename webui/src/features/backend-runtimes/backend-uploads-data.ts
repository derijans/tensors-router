import type { RunningBackendUpload } from "../../types";

export function uploadIsRunning(uploads: readonly RunningBackendUpload[]): boolean {
  return uploads.length > 0;
}

export function runningUpload(uploads: readonly RunningBackendUpload[], nodeID: string, backendID: string): RunningBackendUpload | null {
  return uploads.find(upload => upload.nodeID === nodeID && upload.backendID === backendID) ?? null;
}
