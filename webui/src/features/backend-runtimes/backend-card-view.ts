import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import type { BackendManagementState, BackendRuntimeOverview, BackendSource } from "../../types";
import { badge, badgeRow } from "../../ui/badge";
import { buttonStrip } from "../../ui/buttons";
import { errorAlert, mutedText } from "../../ui/text";
import { type BackendButton, backendButton } from "./backend-button-view";
import {
  type BackendActions,
  type BackendInUse,
  backendActions,
  backendInUse,
  installationName,
  outdatedRunningNames,
  trustLabel
} from "./backend-status-data";
import { installationRows } from "./installation-history-data";
import { historyMarkup } from "./installation-history-view";
import { noticeMarkup } from "./management-view";
import { type ShownUpload, operationMarkup, uploadProgressMarkup } from "./operation-progress-view";
import { updateSummaryOf } from "./update-summary-data";

export interface BackendCardModel {
  management: BackendManagementState;
  backend: BackendRuntimeOverview;
  upload: ShownUpload | null;
  showsAllHistory: boolean;
  error: string;
  now: Date;
}

export function backendCardID(backendID: string): string {
  return `backendCard-${backendID}`;
}

export function backendCardFrame(backend: BackendRuntimeOverview): SafeHTML {
  return html`<article id="${backendCardID(backend.id)}" class="card backend-runtime-card" tabindex="-1" aria-label="${backend.display_name}"></article>`;
}

export function backendCardMarkup(model: BackendCardModel): SafeHTML {
  const {management, backend, upload, now} = model;
  const uploading = upload !== null;
  const actions = backendActions(management, backend, uploading, now);
  const outdated = outdatedRunningNames(backend);
  return html`
    <h2>${backend.display_name}</h2>
    <dl class="backend-facts">
      <div><dt>In use</dt><dd>${inUseMarkup(backendInUse(management, backend), management.enabled)}</dd></div>
      ${backend.wrapper_path ? html`<div><dt>Wrapper</dt><dd>${wrapperMarkup(backend.wrapper_path)}</dd></div>` : emptyHTML}
      ${management.enabled ? html`<div><dt>Source</dt><dd>${sourceMarkup(backend)}</dd></div>` : emptyHTML}
      ${management.enabled ? updateMarkup(backend, now) : emptyHTML}
    </dl>
    ${noticeMarkup(outdated.length > 0 ? `Still running until its next start: ${outdated.join(", ")}` : "")}
    ${upload ? uploadProgressMarkup(backend.id, upload) : lastOperation(backend, now)}
    ${model.error ? errorAlert(model.error, "backend-error") : emptyHTML}
    ${management.enabled ? actionButtons(backend.id, actions) : emptyHTML}
    <section class="backend-history-section" aria-label="History of ${backend.display_name}">
      <div class="backend-history-head"><h3>History</h3>${backendButton({action: "events", label: "All actions", accessibleName: `All actions of ${backend.display_name}`, backendID: backend.id, look: "link"})}</div>
      ${historyMarkup(backend.id, installationRows(management, backend, uploading), model.showsAllHistory)}
    </section>
  `;
}

function lastOperation(backend: BackendRuntimeOverview, now: Date): SafeHTML {
  return backend.operation ? operationMarkup(backend.operation, now) : emptyHTML;
}

function inUseMarkup(inUse: BackendInUse, managed: boolean): SafeHTML {
  switch (inUse.kind) {
    case "none":
      return html`<span>${managed ? "No backend installed" : "config.yaml names no binary"}</span>`;
    case "config_file":
      return html`<code>${inUse.path}</code>${mutedText("from config.yaml")}`;
    case "installation": {
      const {installation} = inUse;
      const trust = trustLabel(installation.trust);
      const name = installationName(installation);
      return html`
        ${badgeRow(html`<strong>${name}</strong>${installation.build !== name ? mutedText(installation.build) : emptyHTML}${badge(trust.label, trust.tone)}`)}
        ${inUse.path ? html`<code class="backend-path muted">${inUse.path}</code>` : emptyHTML}
        ${inUse.problem ? errorAlert(inUse.problem, "backend-error") : emptyHTML}
      `;
    }
  }
}

function wrapperMarkup(wrapperPath: string): SafeHTML {
  return html`<code class="backend-path">${wrapperPath}</code>${mutedText("The router starts this program instead of the backend. It decides which program really runs.", "p", "backend-update-notes")}`;
}

function sourceMarkup(backend: BackendRuntimeOverview): SafeHTML {
  return badgeRow(html`<span>${sourceText(backend.source, backend.official_repository)}</span>${backendButton({action: "source", label: "Change", accessibleName: `Change the source of ${backend.display_name}`, backendID: backend.id, look: "link"})}`);
}

function sourceText(source: BackendSource, officialRepository: string): SafeHTML {
  switch (source.kind) {
    case "github":
      return html`GitHub <code>${source.repository_url}</code>${source.asset_pattern ? html`, files <code>${source.asset_pattern}</code>` : emptyHTML}${source.include_prereleases ? ", with prereleases" : ""}`;
    case "link":
      return html`Link <code>${source.link_url}</code>${source.link_sha256 ? "" : ", without a SHA-256"}`;
    default:
      return html`Official <code>${officialRepository}</code>`;
  }
}

function updateMarkup(backend: BackendRuntimeOverview, now: Date): SafeHTML {
  const summary = updateSummaryOf(backend, now);
  if (!summary) {
    return emptyHTML;
  }
  const trust = summary.offer === "install" && backend.update.found ? trustLabel(backend.update.found.trust) : null;
  return html`
    <div>
      <dt>Update</dt>
      <dd>
        ${badgeRow(html`<span class="backend-update-text tone-${summary.tone}">${summary.text}</span>${trust ? badge(trust.label, trust.tone) : emptyHTML}`)}
        ${summary.error ? errorAlert(summary.error, "backend-error") : emptyHTML}
        ${summary.notes.length > 0 ? mutedText(summary.notes.join(" · "), "p", "backend-update-notes") : emptyHTML}
      </dd>
    </div>
  `;
}

function actionButtons(backendID: string, actions: BackendActions): SafeHTML {
  const offered: (BackendButton | false)[] = [
    actions.install === "update" && {action: "install-update", label: "Install and use", look: "primary", busy: actions.busy},
    actions.install === "link" && {action: "install-link", label: "Install from link", look: "primary", busy: actions.busy},
    actions.install === "choose" && {action: "choose-release", label: "Choose a build", look: "primary", busy: actions.busy},
    actions.check && {action: "check", label: "Check for update"},
    actions.chooseRelease && {action: "choose-release", label: "Other builds", busy: actions.busy},
    actions.upload && {action: "upload", label: "Upload", busy: actions.busy},
    actions.editSettings && {action: "settings", label: "Settings"}
  ];
  return buttonStrip(offered.flatMap(offer => offer ? [backendButton({...offer, backendID})] : []));
}
