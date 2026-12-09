import { type SafeHTML, html } from "../../lib/safe-html";
import { attributeFlag } from "../../ui/attributes";
import type { SelectSearchChoice } from "./select-search-data";

export const selectSearchListID = "selectSearchList";

export function selectSearchOptionID(position: number): string {
  return `selectSearchOption${position}`;
}

export function selectSearchFrameMarkup(): SafeHTML {
  return html`
    <input type="search" class="select-search-input" role="combobox" aria-expanded="true" aria-autocomplete="list" aria-controls="${selectSearchListID}" aria-label="Search options" placeholder="Search…" autocomplete="off" spellcheck="false">
    <ul class="select-search-list" id="${selectSearchListID}" role="listbox"></ul>
  `;
}

export function selectSearchOptionsMarkup(matches: readonly SelectSearchChoice[], activePosition: number): SafeHTML {
  if (matches.length === 0) {
    return html`<li class="select-search-empty" role="presentation">No matches</li>`;
  }
  return html`${matches.map((choice, position) => html`
    <li id="${selectSearchOptionID(position)}" class="select-search-option" role="option" aria-selected="${String(choice.selected)}" data-select-search-position="${position}"${attributeFlag("data-active", position === activePosition)}>${choice.label}</li>
  `)}`;
}
