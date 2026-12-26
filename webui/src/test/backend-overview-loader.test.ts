import { describe, expect, it } from "vitest";
import { createOverviewLoader } from "../features/backend-runtimes/overview-loader";

function nodesAnsweringOnDemand() {
  const waiting = new Map<string, {resolve: (value: string) => void; reject: (error: unknown) => void}>();
  const shown: string[] = [];
  const loader = createOverviewLoader<string>({
    fetchOverview: nodeID => new Promise((resolve, reject) => waiting.set(nodeID, {resolve, reject})),
    show: overview => shown.push(overview),
    showFailure: error => shown.push(`failed: ${String(error)}`)
  });
  return {loader, shown, node: (nodeID: string) => waiting.get(nodeID)};
}

describe("overview loader", () => {
  it("drops the late answer and the late failure of a node that is no longer selected", async () => {
    const {loader, shown, node} = nodesAnsweringOnDemand();
    const loads = [loader.load("slow"), loader.load("broken"), loader.load("selected")];
    node("selected")?.resolve("overview of selected");
    node("slow")?.resolve("overview of slow");
    node("broken")?.reject("unreachable");
    await Promise.all(loads);
    expect(shown).toEqual(["overview of selected"]);
  });

  it("shows nothing any more after it was told to drop the running request", async () => {
    const {loader, shown, node} = nodesAnsweringOnDemand();
    const load = loader.load("atlas");
    loader.dropRunning();
    node("atlas")?.resolve("overview");
    await load;
    expect(shown).toEqual([]);
  });
});
