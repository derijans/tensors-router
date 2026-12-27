import { type SafeHTML, html } from "../../lib/safe-html";
import type { BackendMissingRuntime } from "../../types";
import { mutedText } from "../../ui/text";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";
import { filesMarkup } from "./backend-files-view";
import type { ShownBuild } from "./release-choice-data";
import type { InstallPlace } from "./release-choice-view";

const linkPattern = /(https:\/\/\S*[^\s.,;:)])/;

export function missingRuntimeMarkup(place: InstallPlace, shown: ShownBuild, missing: BackendMissingRuntime): SafeHTML {
  const keepsRunning = place.versionInUse ? ` If this build does not start, ${place.nodeName} keeps using ${place.versionInUse}.` : "";
  return dialogForm(`${place.backendName} ${shown.version} needs more files`, html`
    <p class="dialog-warning">${missing.summary}</p>
    <h3>How to make it work</h3>
    <ol class="backend-steps">${missing.steps.map(step => html`<li>${withLinks(step)}</li>`)}</ol>
    <h3>Install anyway</h3>
    <p>If these files are already on ${place.nodeName}, the build works as it is. If not, it does not start, or it runs without the GPU.${keepsRunning}</p>
    <div class="backend-shown-build">${filesMarkup(shown.files)}</div>
    ${shown.signed ? mutedText("This build is signed.", "p") : html`<p class="dialog-note">This build is not signed. Only GitHub vouches for the file.</p>`}
  `, [submitButton("Install anyway")]);
}

function withLinks(text: string): SafeHTML[] {
  return text.split(linkPattern).map(part => part.startsWith("https://") ? html`<a href="${part}" target="_blank" rel="noreferrer">${part}</a>` : html`${part}`);
}
