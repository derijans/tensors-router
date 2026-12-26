import { jsonRecord } from "../lib/json";
import { reportErrorToConsole } from "./console-report";
import { errorMessage } from "../lib/errors";
import type { ErrorResponse, ValidationIssue } from "../types";

export type WebError = Error & { data: unknown };

let csrfToken = "";

export function setCsrfToken(token: string): void {
  csrfToken = token;
}

export function csrfHeaders(): Record<string, string> {
  return csrfToken ? {"X-CSRF-Token": csrfToken} : {};
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await send(path, options);
  return parseResponse(await response.text()) as T;
}

export async function apiBlob(path: string, options: RequestInit = {}): Promise<Blob> {
  const response = await send(path, options);
  return response.blob();
}

async function send(path: string, options: RequestInit): Promise<Response> {
  const headers = new Headers(options.headers);
  if (options.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (options.method && options.method !== "GET") {
    Object.entries(csrfHeaders()).forEach(([name, value]) => headers.set(name, value));
  }
  const response = await fetch(path, {...options, headers});
  if (!response.ok) {
    const failure = failureFromResponse(await response.text(), response.statusText);
    reportErrorToConsole(`${options.method ?? "GET"} ${path}`, failure, {status: response.status});
    throw failure;
  }
  return response;
}

export function failureFromResponse(text: string, statusText: string): WebError {
  const data = parseResponse(text);
  return webError(responseErrorMessage(data, text, statusText), data);
}

export function errorType(error: unknown): string {
  const type = isWebError(error) ? jsonRecord(jsonRecord(error.data)?.error)?.type : undefined;
  return typeof type === "string" ? type : "";
}

export function errorBody(error: unknown): ErrorResponse {
  if (isWebError(error)) {
    const record = jsonRecord(error.data);
    const validation = validationIssues(record?.validation);
    return validation ? {error: error.message, validation} : {error: error.message};
  }
  return {error: errorMessage(error)};
}

export function isWebError(error: unknown): error is WebError {
  return error instanceof Error && "data" in error;
}

export function parseResponse(text: string): unknown {
  if (!text) {
    return null;
  }
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return {raw: text};
  }
}

function responseErrorMessage(data: unknown, text: string, fallback: string): string {
  const body = jsonRecord(data);
  if (typeof body?.error === "string") {
    return body.error;
  }
  const nested = jsonRecord(body?.error);
  if (typeof nested?.message === "string") {
    return nested.message;
  }
  return text || fallback;
}

function webError(message: string, data: unknown): WebError {
  const error = new Error(message) as WebError;
  error.data = data;
  return error;
}

function validationIssues(value: unknown): ValidationIssue[] | null {
  if (!Array.isArray(value)) {
    return null;
  }
  const issues = value.filter(isValidationIssue);
  return issues.length > 0 ? issues : null;
}

function isValidationIssue(value: unknown): value is ValidationIssue {
  const record = jsonRecord(value);
  return typeof record?.severity === "string" &&
    typeof record.code === "string" &&
    typeof record.message === "string";
}
