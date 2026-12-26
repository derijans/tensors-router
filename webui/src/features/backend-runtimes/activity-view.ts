import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import { formatTimestamp } from "../../lib/format-time";
import type { BackendEvent, BackendRuntimeOverview } from "../../types";
import { badge } from "../../ui/badge";
import { button, closeButton, dialogActions } from "../../ui/buttons";
import { mutedText } from "../../ui/text";
import { installationName } from "./backend-status-data";
import { actionLabel, resultTone } from "./operation-progress-data";

export function activityMarkup(backend: BackendRuntimeOverview, events: readonly BackendEvent[], hasMore: boolean): SafeHTML {
  return html`
    <header class="dialog-head"><h2 id="backendRuntimesDialogTitle">Actions of ${backend.display_name}</h2>${closeButton("Close", {"data-backend-dialog-close": true})}</header>
    ${events.length > 0 ? html`<ul class="backend-events">${events.map(event => eventMarkup(backend, event))}</ul>` : mutedText("Nothing happened yet.", "p")}
    ${dialogActions([
      hasMore ? button("Show older", {id: "backendOlderEvents", "data-backend-older-events": true}) : emptyHTML,
      button("Close", {id: "backendDialogCancel", "data-backend-dialog-close": true})
    ])}
  `;
}

function eventMarkup(backend: BackendRuntimeOverview, event: BackendEvent): SafeHTML {
  const installation = backend.installations.find(candidate => candidate.id === event.installation_id);
  return html`
    <li>
      <div class="badge-row"><strong>${actionLabel(event.action)}</strong>${badge(event.result, resultTone(event.result))}${installation ? html`<span>${installationName(installation)}</span>` : emptyHTML}</div>
      ${event.started_at ? mutedText(formatTimestamp(event.started_at), "small") : emptyHTML}
      ${event.detail ? html`<p class="backend-event-detail">${event.detail}</p>` : emptyHTML}
    </li>
  `;
}
