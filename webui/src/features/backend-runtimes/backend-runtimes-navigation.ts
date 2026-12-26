import { activateTab } from "../shell/navigation";
import { backendNodeIDFor, selectBackendNode } from "./backend-runtimes";

export const backendRuntimesTab = "backends";

export function openBackendRuntimesOf(nodeID: string): void {
  void selectBackendNode(backendNodeIDFor(nodeID));
  activateTab(backendRuntimesTab);
}
