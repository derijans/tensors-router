import { SafeHTML, setHTML } from "./safe-html";

const renderedMarkup = new WeakMap<Element, string>();

export function renderStable(element: HTMLElement, content: SafeHTML): void {
  const markup = SafeHTML.render(content);
  if (renderedMarkup.get(element) === markup) {
    return;
  }
  renderedMarkup.set(element, markup);
  const focusedID = element.contains(document.activeElement) ? document.activeElement?.id : undefined;
  const scrolled = scrollPositions(element);
  setHTML(element, content);
  restoreScrollPositions(scrolled);
  if (focusedID === undefined) {
    return;
  }
  document.getElementById(focusedID)?.focus({preventScroll: true});
  if (!element.contains(document.activeElement)) {
    element.focus({preventScroll: true});
  }
}

interface ScrollPosition {
  id: string;
  top: number;
  left: number;
}

function scrollPositions(root: HTMLElement): ScrollPosition[] {
  return Array.from(root.querySelectorAll("[data-keeps-scroll][id]")).map(({id, scrollTop, scrollLeft}) => ({id, top: scrollTop, left: scrollLeft}));
}

function restoreScrollPositions(positions: readonly ScrollPosition[]): void {
  for (const {id, top, left} of positions) {
    document.getElementById(id)?.scrollTo({top, left, behavior: "instant"});
  }
}
