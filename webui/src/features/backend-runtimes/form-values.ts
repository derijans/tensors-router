export function formText(values: FormData, field: string): string {
  const value = values.get(field);
  return typeof value === "string" ? value : "";
}

export function formChecked(values: FormData, field: string): boolean {
  return values.get(field) !== null;
}
