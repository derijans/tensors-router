import { backendModeKey, backendModeOrDefault, isBackendMode } from "../../../domain/backend-mode";
import { allNodeFiles, nodeByID } from "../../../state/inventory-selectors";
import { state } from "../../../state/app-state";
import type { FieldRenderContext, Model, NodeInventory } from "../../../types";

export function selectedNode(): NodeInventory | null {
  return nodeByID(state.simpleCook.nodeID) ?? (state.inventory?.nodes ?? [])[0] ?? null;
}

export function selectedConfig(): Model | null {
  const node = selectedNode();
  return (node?.models ?? []).find(model => model.local_id === state.simpleCook.configID) ?? null;
}

export function simpleBackendMode(): string {
  const value = state.simpleCook.fields[backendModeKey];
  return isBackendMode(value) ? value : backendModeOrDefault(selectedConfig()?.backend_mode || selectedNode()?.backend_mode);
}

export function fieldRenderContext(): FieldRenderContext {
  const node = selectedNode();
  const nodeID = node?.node_id || "";
  const nodeModels = node?.models ?? [];
  return {
    node,
    nodeFiles: allNodeFiles().filter(file => file.node_id === nodeID),
    nodeModels,
    otherNodeModels: nodeModels.filter(model => model.local_id !== state.simpleCook.configID),
    comparableBySection: new Map<string, Model[]>(),
    currentFields: state.simpleCook.fields,
    backendMode: simpleBackendMode()
  };
}
