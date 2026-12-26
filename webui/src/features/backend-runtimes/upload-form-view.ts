import { type SafeHTML, html } from "../../lib/safe-html";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";

export function uploadFormMarkup(backendName: string, nodeName: string): SafeHTML {
  return dialogForm(`Upload ${backendName}`, html`
    <p class="dialog-warning">The uploaded program runs on <strong>${nodeName}</strong> with the rights of the router. Upload only a build you trust.</p>
    <label>File<input id="backendUploadFile" name="file" type="file" required></label>
    <p class="dialog-note">A .zip, .tar.gz or .tgz archive, or a single program. A program that needs its own libraries must be uploaded as an archive.</p>
    <label>Version name (optional)<input id="backendUploadLabel" name="label" type="text" maxlength="100" autocomplete="off" placeholder="my-build"></label>
    <label>Expected SHA-256 (optional)<input id="backendUploadDigest" name="sha256" type="text" pattern="\\s*[0-9a-fA-F]{64}\\s*" title="64 hexadecimal characters" autocomplete="off" spellcheck="false"></label>
    <p class="dialog-note">The router calculates the SHA-256 and shows it afterwards. The new version is used only after you choose it in the history.</p>
  `, [submitButton("Upload")]);
}
