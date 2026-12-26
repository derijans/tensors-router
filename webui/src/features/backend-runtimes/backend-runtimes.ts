import { getBackendRuntimes } from "../../api/backend-runtimes-api";
import { errorType } from "../../api/client";
import { errorMessage } from "../../lib/errors";
import { state } from "../../state/app-state";
import type { BackendRuntimesResponse } from "../../types";
import { adminTokenKeeper } from "../admin-token/admin-token-prompt";
import { backendNodeOptions, reachableSlaveIDs, selectableBackendNodeID, thisRouterNodeID } from "./backend-nodes-data";
import { renderBackendRuntimes, renderUpdateFlag } from "./backend-runtimes-render";
import { createOverviewLoader } from "./overview-loader";
import { backendIsBusy } from "./backend-status-data";
import { cancelAllUploads } from "./backend-uploads";
import { runningUpload } from "./backend-uploads-data";

const operationPollMilliseconds = 2_000;
const usualPollMilliseconds = 15_000;

let tabIsActive = false;
let pollTimer: number | null = null;

const loader = createOverviewLoader<BackendRuntimesResponse>({
  fetchOverview,
  show: overview => {
    state.backendRuntimes.overview = overview;
    state.backendRuntimes.failure = null;
    state.backendRuntimes.byNode[overview.node_id] = overview;
    finishLoad();
  },
  showFailure: error => {
    state.backendRuntimes.failure = {type: errorType(error), message: errorMessage(error)};
    finishLoad();
  }
});

export async function loadBackendRuntimes(): Promise<void> {
  stopPollTimer();
  const {backendRuntimes} = state;
  const nodeID = selectableBackendNodeID(backendNodeOptions(state.inventory), backendRuntimes.nodeID);
  if (nodeID !== backendRuntimes.nodeID) {
    showNode(nodeID);
  }
  backendRuntimes.loading = true;
  renderBackendRuntimes();
  await loader.load(nodeID);
}

export function refreshBackendRuntimes(): void {
  void loadBackendRuntimes();
  void loadOtherNodes();
}

export async function selectBackendNode(nodeID: string): Promise<void> {
  showNode(nodeID);
  await loadBackendRuntimes();
}

export function backendNodeIDFor(nodeID: string): string {
  return selectableBackendNodeID(backendNodeOptions(state.inventory), nodeID);
}

export function setBackendRuntimesActive(active: boolean): void {
  tabIsActive = active;
  stopPollTimer();
  if (active) {
    void loadBackendRuntimes();
  }
}

export function stopBackendRuntimes(): void {
  setBackendRuntimesActive(false);
  loader.dropRunning();
  cancelAllUploads();
  adminTokenKeeper.forget();
}

function showNode(nodeID: string): void {
  Object.assign(state.backendRuntimes, {nodeID, overview: null, failure: null, notImported: [], actionErrors: {}, fullHistories: []});
}

function finishLoad(): void {
  state.backendRuntimes.loading = false;
  renderBackendRuntimes();
  scheduleNextPoll();
}

function scheduleNextPoll(): void {
  stopPollTimer();
  if (tabIsActive) {
    pollTimer = window.setTimeout(() => void loadBackendRuntimes(), operationIsRunning() ? operationPollMilliseconds : usualPollMilliseconds);
  }
}

function stopPollTimer(): void {
  if (pollTimer !== null) {
    window.clearTimeout(pollTimer);
    pollTimer = null;
  }
}

function operationIsRunning(): boolean {
  const {overview, uploads, nodeID} = state.backendRuntimes;
  return overview?.backends.some(backend => backendIsBusy(backend, runningUpload(uploads, nodeID, backend.id) !== null)) ?? false;
}

function fetchOverview(nodeID: string): Promise<BackendRuntimesResponse> {
  return adminTokenKeeper.runWithoutAsking(adminToken => getBackendRuntimes({nodeID, adminToken}));
}

async function loadOtherNodes(): Promise<void> {
  const nodeIDs = [thisRouterNodeID, ...reachableSlaveIDs(state.inventory)].filter(nodeID => nodeID !== state.backendRuntimes.nodeID);
  const overviews = await Promise.allSettled(nodeIDs.map(fetchOverview));
  for (const overview of overviews) {
    if (overview.status === "fulfilled") {
      state.backendRuntimes.byNode[overview.value.node_id] = overview.value;
    }
  }
  renderUpdateFlag();
}
