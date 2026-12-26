import type { BackendManagementState, BackendRuntimesResponse, Tone } from "../../types";

export interface ManagementSummary {
  label: string;
  tone: Tone;
  text: string;
  canEnable: boolean;
  canDisable: boolean;
}

export function managementSummary(management: BackendManagementState): ManagementSummary {
  if (management.locked) {
    return {
      label: "Locked",
      tone: "warning",
      text: "Locked by force_disable_backend_management in config.yaml. This node uses the backends and settings from config.yaml.",
      canEnable: false,
      canDisable: false
    };
  }
  if (management.enabled) {
    return {label: "On", tone: "success", text: "Settings come from the database of this node.", canEnable: false, canDisable: true};
  }
  return {
    label: "Off",
    tone: "neutral",
    text: "Backends and their settings come from config.yaml. Turn management on to install, switch and update them here.",
    canEnable: true,
    canDisable: false
  };
}

export interface LoadFailure {
  type: string;
  message: string;
}

export interface FailureNotice {
  text: string;
  detail: string;
  offersToken: boolean;
}

export function failureNotice(failure: LoadFailure, nodeName: string): FailureNotice {
  const notice = (text: string, detail = ""): FailureNotice => ({text, detail, offersToken: false});
  switch (failure.type) {
    case "admin_token_required":
      return {text: "An admin token is needed to see the backends.", detail: failure.message, offersToken: true};
    case "node_update_required":
      return notice(`The router on ${nodeName} is too old to manage its backends. Update it first.`);
    case "node_unreachable":
      return notice(`${nodeName} cannot be reached.`, failure.message);
    case "node_refused_cluster_token":
      return notice(`${nodeName} did not accept the cluster token of this router.`);
    case "not_found":
      return notice("Backends cannot be managed here.", "If this router is a slave, use the WebUI of its master. If it is an older version, update it first.");
    default:
      return notice(`The backends of ${nodeName} cannot be shown.`, failure.message);
  }
}

export function restartNotice(overview: BackendRuntimesResponse, isRemote: boolean): string {
  const keys = overview.management.pending_router_restart;
  if (keys.length === 0) {
    return "";
  }
  const advice = isRemote ? "Restart the router on that node." : "Restart the router.";
  return `Waiting for a router restart: ${keys.join(", ")}. ${advice}`;
}
