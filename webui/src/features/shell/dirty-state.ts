import { confirmDestructive } from "./dialogs";
import { state } from "../../state/app-state";
import { cookElements } from "../cook/cook-elements";
import { uploadIsRunning } from "../backend-runtimes/backend-uploads-data";

export function registerDirtyStateGuard(): void {
  window.addEventListener("beforeunload", event => {
    if (!hasDirtyWork() && !uploadIsRunning(state.backendRuntimes.uploads)) {
      return;
    }
    event.preventDefault();
  });
}

export function hasDirtyWork(): boolean {
  return simpleCookDirty() || constructorDirty();
}

export async function confirmDiscardDirtyWork(action: string): Promise<boolean> {
  if (!hasDirtyWork()) {
    return true;
  }
  return confirmDestructive("Discard unsaved work?", `${action} will discard changes that have not been applied.`, "Discard changes");
}

export async function confirmStoppingUploads(action: string): Promise<boolean> {
  if (!uploadIsRunning(state.backendRuntimes.uploads)) {
    return true;
  }
  return confirmDestructive("Stop the running upload?", `${action} ends the upload of a backend. The router discards what arrived so far.`, "Stop upload");
}

export function markSimpleCookClean(): void {
  state.simpleCook.cleanFields = structuredClone(state.simpleCook.fields);
  state.simpleCook.cleanID = cookElements.cookIdInput.value.trim();
}

export function isSimpleCookDirty(): boolean {
  return simpleCookDirty();
}

export function markConstructorClean(): void {
  state.constructor.cleanSnapshot = constructorSnapshot();
}

function simpleCookDirty(): boolean {
  return JSON.stringify(state.simpleCook.fields) !== JSON.stringify(state.simpleCook.cleanFields) ||
    cookElements.cookIdInput.value.trim() !== state.simpleCook.cleanID;
}

function constructorDirty(): boolean {
  return constructorSnapshot() !== state.constructor.cleanSnapshot;
}

function constructorSnapshot(): string {
  return JSON.stringify({
    lanes: state.constructor.lanes,
    targets: state.constructor.targetNodes,
    laneOptions: state.constructor.laneOptions,
    backendMode: state.constructor.backendMode,
    backendTouched: state.constructor.backendTouched,
    options: state.constructor.options,
    id: cookElements.advancedCookIdInput.value.trim()
  });
}
