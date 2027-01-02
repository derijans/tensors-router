import type { BackendInstallProfile, BackendInstallProfiles, BackendManagementState, NodeStateBackend } from "../../../types";
import { lookupOr } from "../../../lib/collections";

export const vllmBackendID = "vllm";
export const unverifiedTrust = "unverified";

export type SettingsAccess = "editable" | "management_off" | "locked" | "unknown";

export type InstallOffer =
  | {kind: "devices"; profiles: readonly BackendInstallProfile[]; unverifiedAllowed: boolean}
  | {kind: "node_decides"; reason: string}
  | {kind: "unavailable"; reason: string};

const outdatedErrorTypes: readonly string[] = ["node_update_required", "not_found", "companion_update_required"];

const deviceNames: Record<string, string> = {cpu: "CPU", cuda: "NVIDIA GPU (CUDA)", rocm: "AMD GPU (ROCm)"};
const buildNames: Record<string, string> = {cpu: "CPU", cuda: "CUDA", rocm: "ROCm"};
const missingDeviceTexts: Record<string, string> = {cuda: "No NVIDIA GPU was found", rocm: "No AMD GPU was found"};

export function deviceName(device: string): string {
  return lookupOr(deviceNames, device, device);
}

export function diskSize(bytes: number): string {
  return `${(bytes / 1e9).toFixed(1)} GB`;
}

export function missingDeviceText(device: string): string {
  return lookupOr(missingDeviceTexts, device, `No ${device} device was found`);
}

const unusableDeviceTexts: Record<string, string> = {
  cuda: "An NVIDIA device was found, but vLLM cannot use it. Check that the driver is 580 or newer, that the router may open /dev/nvidia*, and, in a container, that the GPU is passed through together with its driver.",
  rocm: "The AMD driver is loaded, but vLLM cannot use a GPU. Check that the machine has an AMD GPU that this ROCm build supports, and that the router may open /dev/kfd and /dev/dri (groups render and video)."
};

export function unusableDeviceText(device: string): string {
  return lookupOr(unusableDeviceTexts, device, `A ${device} device was found, but vLLM cannot use it. Check its driver and permissions.`);
}

export function offeredInstall(response: BackendInstallProfiles): InstallOffer {
  return {kind: "devices", profiles: response.profiles, unverifiedAllowed: response.unverified_install_allowed};
}

export function failedOffer(errorType: string, message: string, nodeID: string): InstallOffer {
  if (!outdatedErrorTypes.includes(errorType)) {
    return {kind: "unavailable", reason: message};
  }
  const outdated = errorType === "companion_update_required" ? "vLLM companion" : "router";
  return {kind: "node_decides", reason: `The ${outdated} on ${nodeID} is too old to offer a choice of devices. Update it to choose CPU, CUDA or ROCm here. Until then it picks the device itself and installs only what its own config.yaml allows.`};
}

export function settingsAccess(management: BackendManagementState | undefined): SettingsAccess {
  if (!management) {
    return "unknown";
  }
  if (management.locked) {
    return "locked";
  }
  return management.enabled ? "editable" : "management_off";
}

export function needsOptIn(offer: InstallOffer): boolean {
  return offer.kind === "devices" && !offer.unverifiedAllowed && offer.profiles.some(profile => profile.trust === unverifiedTrust);
}

export function selectedProfile(offer: InstallOffer, wantedID: string): BackendInstallProfile | undefined {
  if (offer.kind !== "devices") {
    return undefined;
  }
  const possible = offer.profiles.filter(profile => !profile.blocked_reason);
  return possible.find(profile => profile.id === wantedID) ?? possible.find(profile => profile.recommended) ?? possible.find(profile => profile.device_present);
}

export function canStartInstall(offer: InstallOffer, selected: BackendInstallProfile | undefined): boolean {
  return offer.kind === "node_decides" || selected !== undefined;
}

export function installationText(backend: NodeStateBackend): string {
  if (!backend.install_proof) {
    return "";
  }
  const device = backend.install_device ?? "";
  const build = device ? ` for ${lookupOr(buildNames, device, device)}` : "";
  return `vLLM ${backend.runtime_version ?? ""}${build}. ${proofText(backend, device)}`;
}

function proofText(backend: NodeStateBackend, device: string): string {
  if (backend.install_proof === "serving") {
    return "It served a test model when it was installed.";
  }
  if (backend.install_device_unusable) {
    return `Installed, not proven to serve. ${unusableDeviceText(device)}`;
  }
  if (backend.install_device_missing) {
    return `Installed, not proven to serve: ${withLowerFirst(missingDeviceText(device))}.`;
  }
  return "Installed, not proven to serve: only the import was checked.";
}

export function ggufSupportText(backend: NodeStateBackend): string {
  if (!backend.install_proof || backend.install_device !== "cuda") {
    return "";
  }
  if (backend.gguf_plugin_version) {
    return "GGUF files: supported (experimental).";
  }
  if (backend.gguf_plugin_error) {
    return `GGUF files: not supported, because the plugin could not be added. ${backend.gguf_plugin_error}`;
  }
  return "GGUF files: not supported by this installation. Install CUDA again to add the support.";
}

function withLowerFirst(text: string): string {
  return text.charAt(0).toLowerCase() + text.slice(1);
}

export function asSentence(text: string): string {
  return `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
}

const phaseTexts: Record<string, string> = {
  authorizing_manifest: "Checking the package source",
  detecting_prerequisites: "Checking this machine",
  downloading: "Downloading",
  installing: "Installing",
  creating_environment: "Creating the Python environment",
  installing_packages: "Downloading and installing packages",
  smoke_testing: "Checking the installation",
  promoting: "Switching to the new installation"
};

export function phaseText(phase: string | undefined): string {
  return phase ? lookupOr(phaseTexts, phase, phase) : "Initializing";
}
