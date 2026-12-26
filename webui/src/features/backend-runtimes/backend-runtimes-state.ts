import type { BackendRuntimeOverview, BackendRuntimesResponse, RunningBackendUpload } from "../../types";
import { runningUpload } from "./backend-uploads-data";
import { state } from "../../state/app-state";
import type { BackendRuntimesTarget } from "../../api/backend-runtimes-api";
import { adminTokenKeeper } from "../admin-token/admin-token-prompt";
import { thisRouterNodeID } from "./backend-nodes-data";

export const managementScope = "management";

export interface ShownBackend {
  nodeID: string;
  nodeName: string;
  backend: BackendRuntimeOverview;
  overview: BackendRuntimesResponse;
}

export function shownBackend(backendID: string): ShownBackend {
  const {nodeID, overview} = state.backendRuntimes;
  const backend = overview?.backends.find(candidate => candidate.id === backendID);
  if (!overview || !backend) {
    throw new Error("This backend is not shown any more.");
  }
  return {nodeID, nodeName: overview.node_id || "this router", backend, overview};
}

export function asAdmin<T>(nodeID: string, action: (target: BackendRuntimesTarget) => Promise<T>): Promise<T> {
  return adminTokenKeeper.run(adminToken => action({nodeID, adminToken}));
}

export function selectedNodeName(): string {
  const {nodeID, overview} = state.backendRuntimes;
  return overview?.node_id || nodeID || "this router";
}

export function isRemoteNode(): boolean {
  return state.backendRuntimes.nodeID !== thisRouterNodeID;
}

export function uploadFor(nodeID: string, backendID: string): RunningBackendUpload | null {
  return runningUpload(state.backendRuntimes.uploads, nodeID, backendID);
}
