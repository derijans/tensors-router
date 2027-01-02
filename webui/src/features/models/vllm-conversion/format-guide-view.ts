import { type SafeHTML, emptyHTML, html } from "../../../lib/safe-html";
import type { FormatAdvice, FormatGuide } from "../../../types";
import { attributeFlag } from "../../../ui/attributes";
import { badge, badgeRow } from "../../../ui/badge";
import { mutedText } from "../../../ui/text";

export const formatListID = "conversionFormats";

export function formatGuide(guide: FormatGuide, listIsOpen: boolean): SafeHTML {
  const own = guide.your_file;
  return html`
    <section class="conversion-guide">
      <h3>Which format fits vLLM?</h3>
      ${own ? html`<p><strong>Your file: ${own.title}.</strong> ${own.text}</p>` : emptyHTML}
      ${guide.download_hint ? html`<p><strong>To download:</strong> ${guide.download_hint}</p>` : emptyHTML}
      <details id="${formatListID}"${attributeFlag("open", listIsOpen)}>
        <summary>All formats</summary>
        <dl class="conversion-formats">${guide.formats.map(format => formatEntry(format, format.id === own?.id))}</dl>
        ${mutedText(guide.rule_of_thumb, "p")}
      </details>
    </section>
  `;
}

function formatEntry(format: FormatAdvice, isOwn: boolean): SafeHTML {
  return html`<dt>${isOwn ? badgeRow(html`<strong>${format.title}</strong>${badge("Your file", "info")}`) : format.title}</dt><dd>${format.text}</dd>`;
}
