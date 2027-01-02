import { getWaitingConversions } from "../../../api/vllm-conversion-api";
import { state } from "../../../state/app-state";
import type { NodeInventory, WaitingConversion } from "../../../types";
import { refreshInventory } from "../../shell/refresh";
import { renderTables } from "../../shell/render-dashboard";
import { unfinished } from "./vllm-conversion-data";

const pollIntervalMilliseconds = 2000;

type WaitingListener = (waiting: readonly WaitingConversion[]) => void;

let pollTimer: number | undefined;
let listener: WaitingListener | null = null;

export async function loadWaitingConversions(nodes: readonly NodeInventory[]): Promise<void> {
  const ready = nodes.filter(node => node.vllm?.ready);
  const known = state.models.waitingConversions;
  const answers = await Promise.all(ready.map(node => getWaitingConversions(node.node_id).catch(() => known.filter(conversion => conversion.node_id === node.node_id))));
  state.models.waitingConversions = answers.flat();
  schedulePoll();
}

export function watchWaitingConversions(next: WaitingListener | null): void {
  listener = next;
  schedulePoll();
}

function schedulePoll(): void {
  const someoneLooks = listener !== null || state.activeTab === "models";
  if (pollTimer !== undefined || !someoneLooks || unfinished(state.models.waitingConversions).length === 0) {
    return;
  }
  pollTimer = window.setTimeout(() => void poll(), pollIntervalMilliseconds);
}

async function poll(): Promise<void> {
  pollTimer = undefined;
  const before = unfinished(state.models.waitingConversions).length;
  await loadWaitingConversions(state.inventory?.nodes ?? []);
  if (unfinished(state.models.waitingConversions).length < before) {
    await refreshInventory().catch(() => undefined);
  } else if (state.activeTab === "models") {
    renderTables();
  }
  listener?.(state.models.waitingConversions);
}
