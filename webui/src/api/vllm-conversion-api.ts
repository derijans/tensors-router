import { api } from "./client";
import { uploadFile } from "./upload-client";
import type { ConversionDraft, ConversionPreview, ConversionRequest, ConversionResult, WaitingConversion } from "../types";

const conversionsPath = "/api/vllm-conversions";

export function previewConversion(request: ConversionRequest): Promise<ConversionPreview> {
  return post<ConversionPreview>("/preview", request);
}

export function startConversionDraft(request: ConversionRequest): Promise<ConversionDraft> {
  return post<ConversionDraft>("/drafts", request);
}

export function applyConversion(request: ConversionRequest): Promise<ConversionResult> {
  return post<ConversionResult>("/apply", request);
}

export function uploadConversionFile(nodeID: string, draftID: string, file: File): Promise<ConversionDraft> {
  const query = new URLSearchParams({node_id: nodeID, draft_id: draftID, name: file.name});
  return uploadFile<ConversionDraft>({path: `${conversionsPath}/drafts/file?${query}`, file, headers: {}});
}

export async function getWaitingConversions(nodeID: string): Promise<WaitingConversion[]> {
  const response = await api<{conversions: WaitingConversion[]}>(`${conversionsPath}/waiting?${new URLSearchParams({node_id: nodeID})}`);
  return response.conversions;
}

export async function cancelWaitingConversion(nodeID: string, waitingID: string): Promise<void> {
  await post("/waiting/cancel", {node_id: nodeID, waiting_id: waitingID});
}

function post<T>(path: string, request: object): Promise<T> {
  return api<T>(conversionsPath + path, {method: "POST", body: JSON.stringify(request)});
}
