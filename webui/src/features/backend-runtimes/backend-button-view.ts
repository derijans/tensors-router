import { type SafeHTML } from "../../lib/safe-html";
import { classNames } from "../../ui/attributes";
import { button } from "../../ui/buttons";

export const backendsGroup = "backends";
export const backendInterruptGroup = "backend-interrupt";

export const backendActionNames = [
  "enable",
  "disable",
  "import-again",
  "general-settings",
  "enter-token",
  "install-update",
  "install-link",
  "choose-release",
  "check",
  "upload",
  "settings",
  "source",
  "events",
  "toggle-history",
  "use",
  "delete-files",
  "details",
  "cancel-operation",
  "cancel-upload"
] as const;

export type BackendActionName = typeof backendActionNames[number];

export function isBackendActionName(value: string | undefined): value is BackendActionName {
  return (backendActionNames as readonly (string | undefined)[]).includes(value);
}

export interface BackendButton {
  action: BackendActionName;
  label: string;
  backendID?: string;
  installationID?: string;
  accessibleName?: string;
  look?: "primary" | "danger" | "link";
  busy?: boolean;
}

const lookClasses = {primary: "primary", danger: "danger", link: "link-button"};
const interrupts: readonly BackendActionName[] = ["cancel-operation", "cancel-upload"];
const readOnly: readonly BackendActionName[] = ["toggle-history", "details"];

export function backendButton(options: BackendButton): SafeHTML {
  const busy = options.busy ?? false;
  return button(options.label, {
    id: ["backendAction", options.action, options.backendID, options.installationID].filter(Boolean).join("-"),
    class: options.look ? classNames(lookClasses[options.look]) : undefined,
    "aria-label": options.accessibleName,
    "data-backend-action": options.action,
    "data-backend-id": options.backendID,
    "data-installation-id": options.installationID,
    "data-operation-group": operationGroup(options.action),
    "data-unavailable": busy,
    disabled: busy
  });
}

function operationGroup(action: BackendActionName): string | undefined {
  if (readOnly.includes(action)) {
    return undefined;
  }
  return interrupts.includes(action) ? backendInterruptGroup : backendsGroup;
}
