import { setHTML } from "../../lib/safe-html";
import { type SelectSearchChoice, initialActivePosition, matchingChoices, movedActivePosition } from "./select-search-data";
import { selectSearchFrameMarkup, selectSearchOptionID, selectSearchOptionsMarkup } from "./select-search-view";

interface SelectSearchSession {
  select: HTMLSelectElement;
  choices: SelectSearchChoice[];
  matches: SelectSearchChoice[];
  activePosition: number;
}

interface SelectSearchPicker {
  root: HTMLDivElement;
  input: HTMLInputElement;
  list: HTMLUListElement;
}

let picker: SelectSearchPicker | null = null;
let session: SelectSearchSession | null = null;

export function openSelectSearch(select: HTMLSelectElement, initialQuery: string): void {
  closeSelectSearch(false);
  const {root, input, list} = selectSearchPicker();
  (select.closest("dialog") ?? document.body).append(root);
  session = {select, choices: selectChoices(select), matches: [], activePosition: -1};
  input.value = initialQuery;
  list.setAttribute("aria-multiselectable", String(select.multiple));
  root.showPopover({source: select});
  filterChoices();
  input.focus();
}

export function closeSelectSearch(restoreFocus: boolean): void {
  if (!session || !picker) {
    return;
  }
  const select = session.select;
  session = null;
  if (picker.root.matches(":popover-open")) {
    picker.root.hidePopover();
  }
  if (restoreFocus && select.isConnected) {
    select.focus();
  }
}

export function isSelectSearchOpenFor(select: HTMLSelectElement): boolean {
  return session?.select === select;
}

function selectSearchPicker(): SelectSearchPicker {
  if (picker) {
    return picker;
  }
  const root = document.createElement("div");
  root.className = "select-search";
  root.popover = "manual";
  setHTML(root, selectSearchFrameMarkup());
  const input = root.querySelector("input");
  const list = root.querySelector("ul");
  if (!input || !list) {
    throw new Error("Select search picker markup is incomplete");
  }
  input.addEventListener("input", filterChoices);
  input.addEventListener("keydown", handlePickerKey);
  list.addEventListener("mousedown", event => {
    event.preventDefault();
    commitPosition(clickedPosition(event.target));
  });
  root.addEventListener("focusout", event => {
    if (!(event.relatedTarget instanceof Node) || !root.contains(event.relatedTarget)) {
      closeSelectSearch(false);
    }
  });
  picker = {root, input, list};
  return picker;
}

function selectChoices(select: HTMLSelectElement): SelectSearchChoice[] {
  return Array.from(select.options, (option, index) => ({
    index,
    value: option.value,
    label: option.label || option.text,
    selected: option.selected,
    disabled: option.disabled
  }));
}

function filterChoices(): void {
  if (!session || !picker) {
    return;
  }
  session.matches = matchingChoices(session.choices, picker.input.value);
  session.activePosition = initialActivePosition(session.matches, picker.input.value);
  renderMatches();
}

function renderMatches(): void {
  if (!session || !picker) {
    return;
  }
  setHTML(picker.list, selectSearchOptionsMarkup(session.matches, session.activePosition));
  if (session.activePosition < 0) {
    picker.input.removeAttribute("aria-activedescendant");
    return;
  }
  picker.input.setAttribute("aria-activedescendant", selectSearchOptionID(session.activePosition));
  picker.list.querySelector("[data-active]")?.scrollIntoView({block: "nearest"});
}

function handlePickerKey(event: KeyboardEvent): void {
  if (!session) {
    return;
  }
  switch (event.key) {
    case "ArrowDown":
    case "ArrowUp":
      event.preventDefault();
      session.activePosition = movedActivePosition(session.activePosition, event.key === "ArrowDown" ? 1 : -1, session.matches.length);
      renderMatches();
      return;
    case "Enter":
      event.preventDefault();
      commitPosition(session.activePosition);
      return;
    case "Escape":
      event.preventDefault();
      closeSelectSearch(true);
      return;
    case "Tab":
      closeSelectSearch(false);
  }
}

function clickedPosition(target: EventTarget | null): number {
  const item = target instanceof Element ? target.closest<HTMLElement>("[data-select-search-position]") : null;
  return item ? Number(item.dataset.selectSearchPosition) : -1;
}

function commitPosition(position: number): void {
  const choice = session?.matches[position];
  if (!session || !choice) {
    return;
  }
  const select = session.select;
  const option = select.options[choice.index];
  if (!select.isConnected || !option) {
    closeSelectSearch(false);
    return;
  }
  if (select.multiple) {
    toggleOption(select, option, choice);
    return;
  }
  select.selectedIndex = choice.index;
  announceChange(select);
  closeSelectSearch(true);
}

function toggleOption(select: HTMLSelectElement, option: HTMLOptionElement, choice: SelectSearchChoice): void {
  option.selected = !option.selected;
  choice.selected = option.selected;
  announceChange(select);
  if (!select.isConnected) {
    closeSelectSearch(false);
    return;
  }
  renderMatches();
}

function announceChange(select: HTMLSelectElement): void {
  select.dispatchEvent(new Event("input", {bubbles: true}));
  select.dispatchEvent(new Event("change", {bubbles: true}));
}
