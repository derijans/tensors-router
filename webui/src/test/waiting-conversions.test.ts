import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { WaitingConversion } from "../types";
import { testModel, testNode } from "./factories";

const answers = vi.hoisted(() => ({waiting: [] as WaitingConversion[]}));

vi.mock("../api/vllm-conversion-api", () => ({getWaitingConversions: () => Promise.resolve(answers.waiting)}));
vi.mock("../features/shell/render-dashboard", () => ({renderTables: vi.fn()}));
vi.mock("../features/shell/refresh", async () => {
  const {state} = await import("../state/app-state");
  return {refreshInventory: () => {
    state.inventory!.models = [{...testModel("qwen-vllm"), local_id: "qwen-vllm"}];
    return Promise.resolve();
  }};
});

import { loadWaitingConversions, watchWaitingConversions } from "../features/models/vllm-conversion/waiting-conversions";
import { state } from "../state/app-state";

const downloading: WaitingConversion = {
  id: "w1", node_id: "node-a", name: "qwen-vllm", source: "qwen", repository: "Qwen/Qwen3-0.6B", commit: "0123", state: "downloading", completed_bytes: 1, total_bytes: 2
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("window", {setTimeout});
});

afterEach(() => {
  watchWaitingConversions(null);
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("tells the open dialog about a finished conversion once its config is in the model list, so that it can be loaded", async () => {
  const node = {...testNode(), vllm: {ready: true}};
  state.inventory = {nodes: [node], models: []} as unknown as NonNullable<typeof state.inventory>;
  answers.waiting = [downloading];
  await loadWaitingConversions([node]);
  const seen: [string | undefined, number][] = [];
  watchWaitingConversions(waiting => seen.push([waiting[0]?.state, state.inventory?.models.length ?? 0]));

  answers.waiting = [{...downloading, state: "done"}];
  await vi.advanceTimersByTimeAsync(2500);

  expect(seen).toEqual([["done", 1]]);
});
