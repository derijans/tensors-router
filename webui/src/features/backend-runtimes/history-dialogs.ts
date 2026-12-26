import { getBackendEvents } from "../../api/backend-runtimes-api";
import type { BackendEvent } from "../../types";
import { shownInstallation } from "./backend-runtimes-actions";
import { openBackendDialog, renderBackendDialog } from "./backend-runtimes-dialog";
import { asAdmin, shownBackend } from "./backend-runtimes-state";
import { runBackendTask } from "./backend-task";
import { focusFirstPossible } from "./focus-return";
import { activityMarkup } from "./activity-view";
import { installationDetailsMarkup } from "./installation-history-view";

export function openInstallationDetails(backendID: string, installationID: string): void {
  const shown = shownBackend(backendID);
  openBackendDialog({content: installationDetailsMarkup(shown.backend.display_name, shownInstallation(shown, installationID))});
}

export function openActivity(backendID: string): Promise<void> {
  const {nodeID, backend} = shownBackend(backendID);
  let events: BackendEvent[] = [];
  let nextBeforeID = 0;
  const loadPage = async (): Promise<void> => {
    const page = await asAdmin(nodeID, target => getBackendEvents(target, backendID, nextBeforeID));
    events = [...events, ...page.events];
    nextBeforeID = page.next_before_id ?? 0;
  };
  const markup = (): ReturnType<typeof activityMarkup> => activityMarkup(backend, events, nextBeforeID > 0);
  const showOlder = async (): Promise<void> => {
    await runBackendTask({scope: backendID, label: "Loading the actions…", reload: false, task: async () => {
      await loadPage();
      renderBackendDialog(markup());
    }});
    focusFirstPossible(["backendOlderEvents", "backendDialogCancel"]);
  };
  return runBackendTask({scope: backendID, label: "Loading the actions…", reload: false, task: async () => {
    await loadPage();
    openBackendDialog({
      content: markup(),
      clicked: button => {
        if (button.dataset.backendOlderEvents !== undefined) {
          void showOlder();
        }
      }
    });
  }});
}
