import { describe, expect, it } from "vitest";
import { backendNodeOptions, backendVersions, reachableSlaveIDs, selectableBackendNodeID, updateIsAvailable } from "../features/backend-runtimes/backend-nodes-data";
import { failureNotice, managementSummary, restartNotice } from "../features/backend-runtimes/management-data";
import type { InventoryResponse, NodeInventory } from "../types";
import { backend, installation, management, overview } from "./backend-runtimes-fixtures";
import { testNode } from "./factories";

function node(id: string, role: string, available = true): NodeInventory {
  return {...testNode(), node_id: id, role, available};
}

function inventory(role: string, nodes: NodeInventory[]): InventoryResponse {
  return {role, nodes} as InventoryResponse;
}

const cluster = inventory("master", [node("atlas", "master"), node("worker", "slave"), node("old", "slave", false)]);

describe("node picker", () => {
  it("keeps nodes that are down selectable on a master", () => {
    expect(backendNodeOptions(cluster)).toEqual([
      {nodeID: "", label: "atlas (this router)"},
      {nodeID: "worker", label: "worker"},
      {nodeID: "old", label: "old (down)"}
    ]);
    expect(reachableSlaveIDs(cluster)).toEqual(["worker"]);
  });

  it("falls back to this router when the selected node left the cluster", () => {
    expect(selectableBackendNodeID(backendNodeOptions(cluster), "gone")).toBe("");
    expect(backendNodeOptions(inventory("standalone", [node("atlas", "standalone")]))).toEqual([]);
  });
});

describe("versions and updates for the other tabs", () => {
  const managed = overview({backends: [backend({installations: [installation()], active_installation_id: "0000000a", update: {state: "available"}})]});
  const unmanaged = {...managed, management: management({enabled: false, reason: "switched_off"})};

  it("names a version and an update only while the database applies", () => {
    expect(backendVersions(managed)).toEqual({"llama-server": "b13030"});
    expect(backendVersions(unmanaged)).toEqual({"llama-server": ""});
    expect(updateIsAvailable([unmanaged, managed])).toBe(true);
    expect(updateIsAvailable([unmanaged])).toBe(false);
  });
});

describe("management state", () => {
  it("offers no switch while the force switch is set", () => {
    expect(managementSummary(management({enabled: false, locked: true, reason: "force_disabled"}))).toMatchObject({canEnable: false, canDisable: false});
  });

  it("names the settings that wait for a restart and where to restart", () => {
    const waiting = overview({management: management({pending_router_restart: ["llama.data_dir"]})});
    expect(restartNotice(waiting, true)).toBe("Waiting for a router restart: llama.data_dir. Restart the router on that node.");
    expect(restartNotice(waiting, false)).toBe("Waiting for a router restart: llama.data_dir. Restart the router.");
    expect(restartNotice(overview(), true)).toBe("");
  });

  it("explains why the backends of a node are missing", () => {
    expect(failureNotice({type: "node_update_required", message: "x"}, "worker").text).toContain("too old");
    expect(failureNotice({type: "node_unreachable", message: "refused"}, "worker")).toEqual({text: "worker cannot be reached.", detail: "refused", offersToken: false});
    expect(failureNotice({type: "not_found", message: "endpoint not found"}, "this router").detail).toContain("its master");
    expect(failureNotice({type: "admin_token_required", message: "x"}, "worker").offersToken).toBe(true);
  });
});
