let triggerID = "";
let fallbackID = "";

export function rememberTrigger(trigger: HTMLElement): void {
  triggerID = trigger.id;
  fallbackID = trigger.closest<HTMLElement>("[tabindex='-1'][id]")?.id ?? "";
}

export function returnFocus(): void {
  focusFirstPossible([triggerID, fallbackID]);
}

export function focusFirstPossible(ids: readonly string[]): void {
  for (const id of ids) {
    if (focusIsLost()) {
      document.getElementById(id)?.focus({preventScroll: true});
    }
  }
}

function focusIsLost(): boolean {
  const active = document.activeElement;
  return active === null || active === document.body || active.matches(":disabled") || active.getClientRects().length === 0;
}
