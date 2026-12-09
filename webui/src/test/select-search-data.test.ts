import { describe, expect, it } from "vitest";
import { type SelectSearchChoice, initialActivePosition, isSearchable, matchingChoices, movedActivePosition, openingQuery } from "../features/select-search/select-search-data";

function choice(index: number, value: string, label = value, overrides: Partial<SelectSearchChoice> = {}): SelectSearchChoice {
  return {index, value, label, selected: false, disabled: false, ...overrides};
}

const choices = [
  choice(0, "", "All nodes"),
  choice(1, "node-a", "Workstation A"),
  choice(2, "node-b", "Render box", {selected: true}),
  choice(3, "node-c", "Offline box", {disabled: true})
];

const plainKey = {altKey: false, ctrlKey: false, metaKey: false, multiple: false};

describe("select search", () => {
  it("searches only enabled selects with at least eight options", () => {
    expect(isSearchable({disabled: false, optionCount: 7})).toBe(false);
    expect(isSearchable({disabled: false, optionCount: 8})).toBe(true);
    expect(isSearchable({disabled: true, optionCount: 30})).toBe(false);
  });

  it("matches labels and values case-insensitively and skips disabled options", () => {
    expect(matchingChoices(choices, "BOX").map(match => match.value)).toEqual(["node-b"]);
    expect(matchingChoices(choices, "node-a").map(match => match.label)).toEqual(["Workstation A"]);
    expect(matchingChoices(choices, "  ").map(match => match.index)).toEqual([0, 1, 2]);
  });

  it("starts on the selected option only when nothing is typed", () => {
    expect(initialActivePosition(matchingChoices(choices, ""), "")).toBe(2);
    expect(initialActivePosition(matchingChoices(choices, "o"), "o")).toBe(0);
    expect(initialActivePosition([], "zzz")).toBe(-1);
  });

  it("keeps the active option inside the matches", () => {
    expect(movedActivePosition(0, -1, 3)).toBe(0);
    expect(movedActivePosition(2, 1, 3)).toBe(2);
    expect(movedActivePosition(1, 1, 3)).toBe(2);
    expect(movedActivePosition(-1, 1, 0)).toBe(-1);
  });

  it("opens from the keyboard with the typed character as the query", () => {
    expect(openingQuery({...plainKey, key: "r"})).toBe("r");
    expect(openingQuery({...plainKey, key: "Enter"})).toBe("");
    expect(openingQuery({...plainKey, key: "ArrowDown", altKey: true})).toBe("");
    expect(openingQuery({...plainKey, key: "ArrowDown"})).toBeUndefined();
    expect(openingQuery({...plainKey, key: "c", ctrlKey: true})).toBeUndefined();
    expect(openingQuery({...plainKey, key: "Tab"})).toBeUndefined();
  });

  it("leaves Enter and Space to a multi-select list but opens it on typing", () => {
    expect(openingQuery({...plainKey, key: " ", multiple: true})).toBeUndefined();
    expect(openingQuery({...plainKey, key: "Enter", multiple: true})).toBeUndefined();
    expect(openingQuery({...plainKey, key: "n", multiple: true})).toBe("n");
  });
});
