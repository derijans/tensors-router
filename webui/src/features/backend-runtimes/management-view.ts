import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import type { BackendRuntimesResponse, BackendSetting } from "../../types";
import { badge } from "../../ui/badge";
import { buttonStrip } from "../../ui/buttons";
import { cardHead } from "../../ui/card-head";
import { errorAlert, mutedText } from "../../ui/text";
import { backendButton } from "./backend-button-view";
import { type FailureNotice, managementSummary, restartNotice } from "./management-data";
import { settingsDifferingFromFile, shownSettingValue } from "./settings-form-data";

export interface ManagementViewModel {
  overview: BackendRuntimesResponse;
  isRemote: boolean;
  notImported: readonly string[];
  error: string;
}

export function managementMarkup(model: ManagementViewModel): SafeHTML {
  const {overview} = model;
  const summary = managementSummary(overview.management);
  return html`
    ${cardHead(html`<h2>Management</h2>`, badge(summary.label, summary.tone))}
    <p>${summary.text}</p>
    ${overview.management.enabled ? mutedText(html`Installed backends are stored in <code>${overview.management.directory}</code>`, "p", "backend-path") : emptyHTML}
    ${noticeMarkup(overview.connection_encrypted ? "" : `This router reaches ${overview.node_id} over plain HTTP, so the cluster token can be read on the network. Use HTTPS for this node.`)}
    ${noticeMarkup(restartNotice(overview, model.isRemote))}
    ${noticeMarkup(model.notImported.length > 0 ? `Not taken over from config.yaml: ${model.notImported.join(", ")}` : "")}
    ${model.error ? errorAlert(model.error, "backend-error") : emptyHTML}
    ${buttonStrip([
      summary.canEnable ? backendButton({action: "enable", label: "Turn on", look: "primary"}) : emptyHTML,
      summary.canDisable ? backendButton({action: "disable", label: "Turn off"}) : emptyHTML,
      summary.canDisable ? backendButton({action: "general-settings", label: "General settings"}) : emptyHTML,
      summary.canDisable ? backendButton({action: "import-again", label: "Import config.yaml again"}) : emptyHTML
    ])}
  `;
}

export function noticeMarkup(text: string): SafeHTML {
  return text ? html`<p class="inventory-notice">${text}</p>` : emptyHTML;
}

export function failureMarkup(notice: FailureNotice): SafeHTML {
  return html`
    <div class="card backend-failure" role="alert">
      <p>${notice.text}</p>
      ${notice.detail ? mutedText(notice.detail, "p") : emptyHTML}
      ${notice.offersToken ? buttonStrip([backendButton({action: "enter-token", label: "Enter admin token", look: "primary"})]) : emptyHTML}
    </div>
  `;
}

export function firstImportMarkup(overview: BackendRuntimesResponse): SafeHTML {
  const binaries = overview.backends.filter(backend => backend.binary_path);
  const settings = overview.settings.filter(setting => shownSettingValue(setting.file_value) !== "(empty)");
  return html`
    <div class="backend-import">
      <h3>Binaries</h3>
      ${mutedText("The files stay where they are. A path without a file is skipped.", "p")}
      ${binaries.length > 0 ? html`<ul>${binaries.map(backend => html`<li>${backend.display_name}: <code>${backend.binary_path}</code></li>`)}</ul>` : mutedText("config.yaml names no binary.", "p")}
      <h3>Settings</h3>
      <ul>${settings.map(setting => html`<li><code>${setting.key}</code>: ${setting.file_value}</li>`)}</ul>
      <h3>Sources</h3>
      ${mutedText("The download sources from the updates section. Updates are no longer installed at router start; you install them here.", "p")}
    </div>
  `;
}

export function fileValuesMarkup(settings: readonly BackendSetting[]): SafeHTML {
  const differing = settingsDifferingFromFile(settings);
  if (differing.length === 0) {
    return mutedText("The stored settings are the same as in config.yaml.", "p");
  }
  return html`
    <div class="table-wrap">
      <table class="backend-comparison">
        <thead><tr><th>Setting</th><th>Now</th><th>config.yaml</th></tr></thead>
        <tbody>${differing.map(setting => html`<tr><td><code>${setting.key}</code></td><td>${shownSettingValue(setting.value)}</td><td>${shownSettingValue(setting.file_value)}</td></tr>`)}</tbody>
      </table>
    </div>
  `;
}
