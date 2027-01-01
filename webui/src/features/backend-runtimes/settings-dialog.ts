import { type BackendRuntimesTarget, getBackendRuntimes, saveBackendSettings } from "../../api/backend-runtimes-api";
import { queryElements } from "../../lib/dom";
import { state } from "../../state/app-state";
import type { BackendRuntimesResponse, BackendSetting } from "../../types";
import { loadBackendRuntimes } from "./backend-runtimes";
import { openBackendDialog } from "./backend-runtimes-dialog";
import { asAdmin, shownBackend } from "./backend-runtimes-state";
import { type SettingInput, changedSettings, settingNamedIn, settingsOf, unchangedRestartValue } from "./settings-form-data";
import { applyNowValue, settingErrorID, settingInputID, settingsFormMarkup } from "./settings-form-view";

const generalBackendID = "";

export function openBackendSettings(backendID: string): void {
  const {nodeID, backend, overview} = shownBackend(backendID);
  openSettingsForm({nodeID, overview, backendID, title: `Settings of ${backend.display_name}`, finished: loadBackendRuntimes});
}

export function openGeneralSettings(): void {
  const {nodeID, overview} = state.backendRuntimes;
  if (overview) {
    openSettingsForm({nodeID, overview, backendID: generalBackendID, title: "General backend settings", finished: loadBackendRuntimes});
  }
}

export interface SettingsForm {
  nodeID: string;
  overview: BackendRuntimesResponse;
  backendID: string;
  title: string;
  finished: () => Promise<void>;
}

export function openSettingsForm({nodeID, overview, backendID, title, finished}: SettingsForm): void {
  const settings = settingsOf(overview, backendID);
  openBackendDialog({
    content: settingsFormMarkup(title, settings),
    failed: message => showFieldError(settings, message),
    submit: async (form, submitter) => {
      const applyNow = submitter instanceof HTMLButtonElement && submitter.value === applyNowValue;
      const changed = changedSettings(settings, typedSettings(form));
      if (Object.keys(changed).length > 0 || applyNow) {
        await asAdmin(nodeID, async target => {
          const values = Object.keys(changed).length > 0 ? changed : await currentRestartValue(target, backendID);
          await saveBackendSettings(target, {values, apply_now: applyNow});
        });
      }
      await finished();
    }
  });
}

async function currentRestartValue(target: BackendRuntimesTarget, backendID: string): Promise<Record<string, string>> {
  const current = await getBackendRuntimes(target);
  return unchangedRestartValue(current.settings, backendID);
}

function typedSettings(form: HTMLFormElement): SettingInput[] {
  return Array.from(form.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>("[data-setting-key]")).map(input => ({
    key: input.dataset.settingKey ?? "",
    text: input instanceof HTMLInputElement && input.type === "checkbox" ? String(input.checked) : input.value
  }));
}

function showFieldError(settings: readonly BackendSetting[], message: string): boolean {
  queryElements("[data-setting-error]", HTMLElement).forEach(element => {
    element.textContent = "";
  });
  const key = settingNamedIn(message, settings.map(setting => setting.key));
  const error = document.getElementById(settingErrorID(key));
  if (!error) {
    return false;
  }
  error.textContent = message;
  document.getElementById(settingInputID(key))?.focus();
  error.scrollIntoView({block: "nearest"});
  return true;
}
