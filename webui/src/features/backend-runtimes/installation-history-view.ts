import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import { formatBytes } from "../../lib/format-bytes";
import { formatCalendarDate, formatTimestamp } from "../../lib/format-time";
import type { BackendInstallation } from "../../types";
import { badge } from "../../ui/badge";
import { button, buttonStrip, closeButton, dialogActions } from "../../ui/buttons";
import { presentFactGrid } from "../../ui/fact-grid";
import { mutedText } from "../../ui/text";
import { backendButton } from "./backend-button-view";
import { filesMarkup } from "./backend-files-view";
import { installationName, originLabel, trustLabel } from "./backend-status-data";
import { type InstallationRow, shortenedHistory } from "./installation-history-data";

export function historyMarkup(backendID: string, rows: readonly InstallationRow[], showsAll: boolean): SafeHTML {
  if (rows.length === 0) {
    return mutedText("Nothing was installed here yet.", "p");
  }
  const short = shortenedHistory(rows);
  const shown = showsAll ? rows : short;
  return html`
    <div id="backendHistory-${backendID}" class="table-wrap" data-keeps-scroll>
      <table class="data-table backend-history">
        <thead><tr><th>Version</th><th>Origin</th><th>Trust</th><th>Installed</th><th>Size</th><th>Files</th><th><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>${shown.map(row => rowMarkup(backendID, row))}</tbody>
      </table>
    </div>
    ${short.length < rows.length ? backendButton({action: "toggle-history", label: showsAll ? "Show fewer" : `Show all ${rows.length}`, backendID, look: "link"}) : emptyHTML}
  `;
}

function rowMarkup(backendID: string, row: InstallationRow): SafeHTML {
  const {installation} = row;
  const name = installationName(installation);
  const trust = trustLabel(installation.trust);
  const target = {backendID, installationID: installation.id};
  return html`
    <tr${row.active ? html` class="selected"` : emptyHTML}>
      <td><strong>${name}</strong>${installation.build && installation.build !== name ? mutedText(installation.build, "div", "backend-build") : emptyHTML}</td>
      <td>${originLabel(installation.origin)}</td>
      <td>${badge(trust.label, trust.tone)}</td>
      <td class="backend-nowrap">${installation.installed_at ? formatCalendarDate(installation.installed_at) : "unknown"}</td>
      <td class="backend-nowrap">${formatBytes(installation.size_bytes)}</td>
      <td>${row.state ? badge(row.state.label, row.state.tone) : "On disk"}</td>
      <td>${buttonStrip([
        row.actions.use === "none" ? emptyHTML : backendButton({...target, action: "use", label: "Use", accessibleName: `Use ${name}`, busy: row.actions.use === "busy"}),
        row.actions.deleteFiles === "none" ? emptyHTML : backendButton({...target, action: "delete-files", label: "Delete", accessibleName: `Delete the files of ${name}`, look: "danger", busy: row.actions.deleteFiles === "busy"}),
        backendButton({...target, action: "details", label: "Details", accessibleName: `Details of ${name}`, look: "link"})
      ])}</td>
    </tr>
  `;
}

export function installationDetailsMarkup(backendName: string, installation: BackendInstallation): SafeHTML {
  return html`
    <header class="dialog-head"><h2>${backendName} ${installationName(installation)}</h2>${closeButton("Close", {"data-backend-dialog-close": true})}</header>
    ${presentFactGrid([
      ["Origin", originLabel(installation.origin)],
      ["Trust", trustLabel(installation.trust).label],
      ["Build", installation.build],
      ["Installed", installation.installed_at ? formatTimestamp(installation.installed_at) : ""],
      ["Release ID", installation.release_id ?? ""],
      ["Released", installation.release_published_at ? formatTimestamp(installation.release_published_at) : ""],
      ["Size on disk", formatBytes(installation.size_bytes)],
      ["Installation ID", installation.id]
    ])}
    ${installation.source_url ? html`<p class="backend-path">From <code>${installation.source_url}</code></p>` : emptyHTML}
    ${installation.files.length > 0 ? html`<h3>Received files</h3>${filesMarkup(installation.files)}` : emptyHTML}
    ${dialogActions([button("Close", {"data-backend-dialog-close": true})])}
  `;
}
