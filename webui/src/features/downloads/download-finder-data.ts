export { parseOfficialHFURL } from "./model-link-data";

export function splitSearchFilters(values: string[]): {filters: string[]; apps: string[]; providers: string[]; datasets: string[]; inference: boolean} {
  const unique = [...new Set(values)];
  return {
    filters: unique.filter(value => !/^(?:app|provider|dataset):/.test(value) && value !== "inference:true"),
    apps: unique.filter(value => value.startsWith("app:")).map(value => value.slice(4)),
    providers: unique.filter(value => value.startsWith("provider:")).map(value => value.slice(9)),
    datasets: unique.filter(value => value.startsWith("dataset:")).map(value => value.slice(8)),
    inference: unique.includes("inference:true")
  };
}

export function normalizeModelHash(value: string): string {
  const normalized = value.toLowerCase();
  if (!/^[0-9a-f]{64}$/.test(normalized)) {
    throw new Error("Expected SHA-256 must contain exactly 64 hexadecimal characters");
  }
  return normalized;
}

export function normalizeParameterRange(minimum: string, maximum: string): string | undefined {
  if (!minimum && !maximum) {
    return undefined;
  }
  if ((minimum && !/^\d+(?:\.\d+)?$/.test(minimum)) || (maximum && !/^\d+(?:\.\d+)?$/.test(maximum))) {
    throw new Error("Parameter bounds must be non-negative numbers");
  }
  const minValue = minimum ? `${minimum}B` : "0B";
  const maxValue = maximum ? `${maximum}B` : "";
  return maxValue ? `min:${minValue},max:${maxValue}` : `min:${minValue}`;
}

export function validObservedFilter(value: string): boolean {
  return value.length > 0 && value.length <= 128 && /^[\w.+:/-]+$/u.test(value);
}
