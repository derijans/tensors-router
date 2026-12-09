import { isSearchable, openingQuery } from "./select-search-data";
import { closeSelectSearch, isSelectSearchOpenFor, openSelectSearch } from "./select-search";

export function bindSelectSearch(): void {
  document.addEventListener("mousedown", event => {
    const select = searchableSelect(event.target);
    if (!select || select.multiple || event.button !== 0) {
      return;
    }
    event.preventDefault();
    if (isSelectSearchOpenFor(select)) {
      closeSelectSearch(true);
      return;
    }
    select.focus();
    openSelectSearch(select, "");
  });
  document.addEventListener("keydown", event => {
    const select = searchableSelect(event.target);
    if (!select) {
      return;
    }
    const query = openingQuery({key: event.key, altKey: event.altKey, ctrlKey: event.ctrlKey, metaKey: event.metaKey, multiple: select.multiple});
    if (query === undefined) {
      return;
    }
    event.preventDefault();
    openSelectSearch(select, query);
  });
}

function searchableSelect(target: EventTarget | null): HTMLSelectElement | null {
  if (!(target instanceof HTMLSelectElement)) {
    return null;
  }
  return isSearchable({disabled: target.disabled, optionCount: target.options.length}) ? target : null;
}
