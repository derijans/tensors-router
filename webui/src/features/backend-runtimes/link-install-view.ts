import { type SafeHTML, html } from "../../lib/safe-html";
import type { BackendSource } from "../../types";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";
import { type InstallPlace, activationToggle } from "./release-choice-view";

export function linkInstallMarkup(place: InstallPlace, source: BackendSource): SafeHTML {
  return source.link_sha256 ? checkedLinkMarkup(place, source) : uncheckedLinkMarkup(place, source);
}

function checkedLinkMarkup(place: InstallPlace, source: BackendSource): SafeHTML {
  return dialogForm(`Install ${place.backendName} from the link?`, html`
    <p class="dialog-warning">This file is not signed. It is installed only when it has this SHA-256, which an admin entered. The program runs on ${place.nodeName}.</p>
    <p class="backend-path">Link <code>${source.link_url}</code></p>
    <p class="backend-path">SHA-256 <code>${source.link_sha256}</code></p>
    ${activationToggle(place, true)}
  `, [submitButton("Install")]);
}

function uncheckedLinkMarkup(place: InstallPlace, source: BackendSource): SafeHTML {
  return dialogForm(`Install ${place.backendName} without a check?`, html`
    <p class="dialog-warning">Nothing vouches for this file: it is not signed, and no SHA-256 is stored for the link. Whoever controls the link decides which program runs on ${place.nodeName}. Continue only if you trust the source.</p>
    <p class="backend-path">Link <code>${source.link_url}</code></p>
    <p class="dialog-note">The router calculates the SHA-256 of the file and shows it in the history. To have the file checked before the install, add its SHA-256 to the source.</p>
    ${activationToggle(place, true)}
  `, [submitButton("Install unchecked file")]);
}
