import { type HTMLValue, type SafeHTML, html } from "../../lib/safe-html";
import { type Attributes } from "../../ui/attributes";
import { button, closeButton, dialogActions, primaryButton } from "../../ui/buttons";
import { backendsGroup } from "./backend-button-view";

export function dialogForm(title: string, fields: HTMLValue, submitButtons: readonly SafeHTML[], dismissLabel = "Cancel"): SafeHTML {
  return html`
    <header class="dialog-head">
      <h2 id="backendRuntimesDialogTitle">${title}</h2>
      ${closeButton("Close", {"data-backend-dialog-close": true})}
    </header>
    <form class="backend-form">
      ${fields}
      ${dialogActions([button(dismissLabel, {id: "backendDialogCancel", "data-backend-dialog-close": true}), ...submitButtons])}
    </form>
  `;
}

export function submitButton(label: string, values: Attributes = {}): SafeHTML {
  return primaryButton(label, {id: "backendDialogSubmit", type: "submit", "data-operation-group": backendsGroup, ...values});
}
