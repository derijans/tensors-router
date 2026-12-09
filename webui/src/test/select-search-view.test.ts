import { describe, expect, it } from "vitest";
import { selectSearchFrameMarkup, selectSearchListID, selectSearchOptionsMarkup } from "../features/select-search/select-search-view";
import { SafeHTML } from "../lib/safe-html";

describe("select search markup", () => {
  it("wires the search input to the listbox", () => {
    const markup = SafeHTML.render(selectSearchFrameMarkup());
    expect(markup).toContain(`role="combobox"`);
    expect(markup).toContain(`aria-controls="${selectSearchListID}"`);
    expect(markup).toContain(`<ul class="select-search-list" id="${selectSearchListID}" role="listbox">`);
  });

  it("marks the active and the selected options and escapes labels", () => {
    const markup = SafeHTML.render(selectSearchOptionsMarkup([
      {index: 4, value: "a", label: "<alpha>", selected: false, disabled: false},
      {index: 7, value: "b", label: "beta", selected: true, disabled: false}
    ], 0));
    expect(markup).toContain(`id="selectSearchOption0" class="select-search-option" role="option" aria-selected="false" data-select-search-position="0" data-active>&lt;alpha&gt;</li>`);
    expect(markup).toContain(`aria-selected="true" data-select-search-position="1">beta</li>`);
  });

  it("says when nothing matches", () => {
    expect(SafeHTML.render(selectSearchOptionsMarkup([], -1))).toContain("No matches");
  });
});
