import type { BackendRuntimesResponse, BackendSetting } from "../../types";

export interface SettingInput {
  key: string;
  text: string;
}

export type SettingEditor = "text" | "number" | "toggle" | "lines" | "json";

export function settingEditor(setting: BackendSetting): SettingEditor {
  switch (setting.kind) {
    case "boolean":
      return "toggle";
    case "integer":
      return "number";
    case "string_list":
      return fitsOnePerLine(listEntries(setting.value)) ? "lines" : "json";
    default:
      return "text";
  }
}

export function settingText(setting: BackendSetting, value = setting.value): string {
  return settingEditor(setting) === "lines" ? listEntries(value).join("\n") : value;
}

export function changedSettings(settings: readonly BackendSetting[], inputs: readonly SettingInput[]): Record<string, string> {
  const changed: Record<string, string> = {};
  for (const input of inputs) {
    const setting = settings.find(candidate => candidate.key === input.key);
    const text = input.text.replaceAll("\r\n", "\n");
    if (setting && text !== settingText(setting)) {
      changed[setting.key] = settingEditor(setting) === "lines" ? encodedLines(text) : text;
    }
  }
  return changed;
}

export function unchangedRestartValue(settings: readonly BackendSetting[], backendID: string): Record<string, string> {
  const setting = settings.find(candidate => candidate.backend_id === backendID && candidate.applies === "backend_start");
  return setting ? {[setting.key]: setting.value} : {};
}

export function settingsOf(overview: BackendRuntimesResponse, backendID: string): BackendSetting[] {
  return overview.settings.filter(setting => (setting.backend_id ?? "") === backendID);
}

export function settingsDifferingFromFile(settings: readonly BackendSetting[]): BackendSetting[] {
  return settings.filter(setting => setting.value !== setting.file_value);
}

export function shownSettingValue(value: string): string {
  return value === "" || value === "[]" ? "(empty)" : value;
}

export function settingNamedIn(message: string, keys: readonly string[]): string {
  return keys.find(key => message.split(/[^\w.]+/).some(word => word.replace(/\.$/, "") === key)) ?? "";
}

function encodedLines(text: string): string {
  return JSON.stringify(text.split("\n").filter(line => line.trim() !== ""));
}

function fitsOnePerLine(entries: readonly string[]): boolean {
  return entries.every(entry => entry.trim() !== "" && !/[\r\n]/.test(entry));
}

function listEntries(value: string): string[] {
  const parsed: unknown = JSON.parse(value);
  return Array.isArray(parsed) ? parsed.map(String) : [];
}
