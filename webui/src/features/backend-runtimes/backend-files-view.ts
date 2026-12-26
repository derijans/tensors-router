import { type SafeHTML, html } from "../../lib/safe-html";
import { formatBytes } from "../../lib/format-bytes";
import type { BackendFile } from "../../types";

export function filesMarkup(files: readonly BackendFile[]): SafeHTML {
  return html`<ul class="backend-files">${files.map(file => html`
    <li>
      <span>${file.name} · ${file.size_bytes > 0 ? formatBytes(file.size_bytes) : "size unknown"}</span>
      <code>SHA-256 ${file.sha256 || "unknown"}</code>
    </li>
  `)}</ul>`;
}
