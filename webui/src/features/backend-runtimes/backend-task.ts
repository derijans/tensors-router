import { errorMessage } from "../../lib/errors";
import { state } from "../../state/app-state";
import { runOperation } from "../shell/operations";
import { ActionAbandonedError } from "../admin-token/admin-token-keeper";
import { backendsGroup } from "./backend-button-view";
import { loadBackendRuntimes } from "./backend-runtimes";
import { renderBackendRuntimes } from "./backend-runtimes-render";
import { returnFocus } from "./focus-return";

export interface BackendTask {
  scope: string;
  label: string;
  group?: string;
  reload?: boolean;
  task: () => Promise<void>;
}

export async function runBackendTask(request: BackendTask): Promise<void> {
  const {nodeID} = state.backendRuntimes;
  await runOperation({key: `backend-${request.scope}`, group: request.group ?? backendsGroup, label: request.label, task: async () => {
    const failure = await failureOf(request.task);
    if (state.backendRuntimes.nodeID !== nodeID) {
      return;
    }
    state.backendRuntimes.actionErrors[request.scope] = failure;
    renderBackendRuntimes();
    if (request.reload ?? true) {
      await loadBackendRuntimes();
    }
  }});
  returnFocus();
}

async function failureOf(task: () => Promise<void>): Promise<string> {
  try {
    await task();
    return "";
  } catch (error) {
    return error instanceof ActionAbandonedError ? "" : errorMessage(error);
  }
}
