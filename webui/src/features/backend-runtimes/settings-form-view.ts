import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import { backendModeLabels } from "../../domain/backend-mode";
import type { BackendSetting } from "../../types";
import { type Attributes, attributes } from "../../ui/attributes";
import { badge } from "../../ui/badge";
import { button } from "../../ui/buttons";
import { checkbox } from "../../ui/form";
import { optionElement } from "../../ui/select";
import { mutedText } from "../../ui/text";
import { backendsGroup } from "./backend-button-view";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";
import { settingEditor, settingText, shownSettingValue } from "./settings-form-data";

const choices: Readonly<Record<string, Readonly<Record<string, string>>>> = {"backend.mode": backendModeLabels};

const appliesBadges: Readonly<Record<BackendSetting["applies"], SafeHTML>> = {
  router_restart: badge("After a router restart", "warning"),
  backend_start: badge("At the next start", "neutral"),
  next_install: badge("At the next install", "neutral")
};

export const applyNowValue = "apply-now";

export function settingsFormMarkup(title: string, settings: readonly BackendSetting[]): SafeHTML {
  const canApplyNow = settings.some(setting => setting.applies === "backend_start");
  return dialogForm(title, html`
    ${settings.map(settingRow)}
    ${canApplyNow ? html`<p class="dialog-note">"Save and restart" restarts this backend after its running requests finish. It also applies values that were saved earlier.</p>` : emptyHTML}
  `, canApplyNow
    ? [button("Save", {id: "backendDialogSave", type: "submit", "data-operation-group": backendsGroup}), submitButton("Save and restart", {value: applyNowValue})]
    : [submitButton("Save")]);
}

export function settingErrorID(key: string): string {
  return `backendSettingError-${key}`;
}

function settingRow(setting: BackendSetting): SafeHTML {
  const differs = setting.value !== setting.file_value;
  return html`
    <div class="backend-setting">
      <div class="backend-setting-head">
        <label for="${settingInputID(setting.key)}"><code>${setting.key}</code></label>
        ${appliesBadges[setting.applies]}
      </div>
      ${mutedText(setting.description, "p")}
      ${settingInput(setting)}
      ${settingEditor(setting) === "lines" ? mutedText("One argument per line.", "small") : emptyHTML}
      ${settingEditor(setting) === "json" ? mutedText("A JSON list, because an argument is empty or contains a line break.", "small") : emptyHTML}
      ${differs ? html`<div class="backend-file-value"><small class="muted">config.yaml</small><pre>${shownSettingValue(settingText(setting, setting.file_value))}</pre></div>` : emptyHTML}
      <p id="${settingErrorID(setting.key)}" class="error-text backend-setting-error" role="alert" data-setting-error></p>
    </div>
  `;
}

export function settingInputID(key: string): string {
  return `backendSetting-${key}`;
}

function settingInput(setting: BackendSetting): SafeHTML {
  const common: Attributes = {id: settingInputID(setting.key), "data-setting-key": setting.key, "aria-describedby": settingErrorID(setting.key)};
  const options = choices[setting.key];
  if (options) {
    return html`<select${attributes(common)}>${Object.entries(options).map(([value, label]) => optionElement(value, label, value === setting.value))}</select>`;
  }
  switch (settingEditor(setting)) {
    case "toggle":
      return checkbox(common, setting.value === "true");
    case "number":
      return html`<input type="number" step="1" required${attributes(common)} value="${setting.value}">`;
    case "lines":
    case "json":
      return html`<textarea rows="5" spellcheck="false"${attributes(common)}>${settingText(setting)}</textarea>`;
    default:
      return html`<input type="text" autocomplete="off" spellcheck="false"${attributes(common)} value="${setting.value}">`;
  }
}
