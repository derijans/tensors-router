import type { BackendRuntimesResponse, InventoryResponse, NodeInventory } from "../../types";

export interface BackendNodeOption {
  nodeID: string;
  label: string;
}

export const thisRouterNodeID = "";

export function backendNodeOptions(inventory: InventoryResponse | null): BackendNodeOption[] {
  if (inventory?.role !== "master") {
    return [];
  }
  const slaves = managedSlaves(inventory);
  if (slaves.length === 0) {
    return [];
  }
  const ownName = inventory.nodes.find(node => node.role === "master")?.node_id;
  return [
    {nodeID: thisRouterNodeID, label: ownName ? `${ownName} (this router)` : "This router"},
    ...slaves.map(slave => ({nodeID: slave.node_id, label: slave.available ? slave.node_id : `${slave.node_id} (down)`}))
  ];
}

export function selectableBackendNodeID(options: readonly BackendNodeOption[], nodeID: string): string {
  return options.some(option => option.nodeID === nodeID) ? nodeID : thisRouterNodeID;
}

export function reachableSlaveIDs(inventory: InventoryResponse | null): string[] {
  return inventory?.role === "master" ? managedSlaves(inventory).filter(slave => slave.available).map(slave => slave.node_id) : [];
}

function managedSlaves(inventory: InventoryResponse): NodeInventory[] {
  return inventory.nodes.filter(node => node.role === "slave" && node.node_id !== "");
}

export function backendVersions(overview: BackendRuntimesResponse | undefined): Record<string, string> {
  if (!overview) {
    return {};
  }
  return Object.fromEntries(overview.backends.map(backend => {
    const active = overview.management.enabled ? backend.installations.find(installation => installation.id === backend.active_installation_id) : undefined;
    return [backend.id, active ? active.version || active.build : ""];
  }));
}

export function updateIsAvailable(overviews: readonly BackendRuntimesResponse[]): boolean {
  return overviews.some(overview => overview.management.enabled && overview.backends.some(backend => backend.update.state === "available"));
}
