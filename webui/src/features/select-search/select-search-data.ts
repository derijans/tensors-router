export const searchableOptionThreshold = 8;

export interface SelectSearchChoice {
  index: number;
  value: string;
  label: string;
  selected: boolean;
  disabled: boolean;
}

export interface SelectSearchCandidate {
  disabled: boolean;
  optionCount: number;
}

export interface SelectSearchKey {
  key: string;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  multiple: boolean;
}

const openingKeys = new Set(["Enter", " ", "F4"]);

export function isSearchable(candidate: SelectSearchCandidate): boolean {
  return !candidate.disabled && candidate.optionCount >= searchableOptionThreshold;
}

export function matchingChoices(choices: readonly SelectSearchChoice[], query: string): SelectSearchChoice[] {
  const needle = query.trim().toLowerCase();
  return choices.filter(choice => !choice.disabled && (choice.label.toLowerCase().includes(needle) || choice.value.toLowerCase().includes(needle)));
}

export function initialActivePosition(matches: readonly SelectSearchChoice[], query: string): number {
  if (matches.length === 0) {
    return -1;
  }
  const selectedPosition = query.trim() === "" ? matches.findIndex(choice => choice.selected) : -1;
  return Math.max(selectedPosition, 0);
}

export function movedActivePosition(position: number, delta: number, count: number): number {
  if (count === 0) {
    return -1;
  }
  return Math.min(count - 1, Math.max(0, position + delta));
}

export function openingQuery(input: SelectSearchKey): string | undefined {
  if (input.ctrlKey || input.metaKey) {
    return undefined;
  }
  if (input.altKey) {
    return input.key === "ArrowDown" && !input.multiple ? "" : undefined;
  }
  if (openingKeys.has(input.key)) {
    return input.multiple ? undefined : "";
  }
  return input.key.length === 1 ? input.key : undefined;
}
