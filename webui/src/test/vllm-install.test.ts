import { describe, expect, it } from "vitest";
import { type InstallOffer, failedOffer, installationText, offeredInstall, selectedProfile, settingsAccess } from "../features/nodes/vllm-install/vllm-install-data";
import { type VLLMInstallModel, vllmInstallMarkup } from "../features/nodes/vllm-install/vllm-install-view";
import { renderNodeStateSnapshot } from "../features/nodes/node-state-view";
import { SafeHTML } from "../lib/safe-html";
import type { BackendInstallProfile, NodeStateBackend } from "../types";
import { management } from "./backend-runtimes-fixtures";

function profile(device: string, overrides: Partial<BackendInstallProfile> = {}): BackendInstallProfile {
  return {id: device, device, device_present: device === "cpu", trust: "unverified", vllm_version: "0.36.0", download_bytes: 4.2e9, installed_bytes: 9.3e9, available_bytes: 40e9, recommended: device === "cpu", ...overrides};
}

function offer(profiles: BackendInstallProfile[], unverifiedAllowed = true): InstallOffer {
  return offeredInstall({node_id: "atlas", backend_id: "vllm", unverified_install_allowed: unverifiedAllowed, profiles});
}

function dialog(overrides: Partial<VLLMInstallModel> = {}): string {
  return SafeHTML.render(vllmInstallMarkup({nodeID: "atlas", replacesInstallation: false, offer: offer([profile("cuda"), profile("cpu"), profile("rocm")]), settings: "editable", selectedID: "", ...overrides}));
}

function startButton(markup: string): string {
  return /<button[^>]*id="backendDialogSubmit"[^>]*>/.exec(markup)?.[0] ?? "";
}

describe("choosing what to install", () => {
  it("preselects the recommended device and keeps the choice of the user", () => {
    const devices = offer([profile("cuda"), profile("cpu")]);
    expect(selectedProfile(devices, "")?.id).toBe("cpu");
    expect(selectedProfile(devices, "cuda")?.id).toBe("cuda");
  });

  it("never selects a blocked device, and a missing one only when the user picks it", () => {
    const devices = offer([profile("cuda"), profile("cpu", {blocked_reason: "needs libnuma.so.1"})]);
    expect(selectedProfile(devices, "cpu")).toBeUndefined();
    expect(startButton(dialog({offer: devices}))).toContain("disabled");
    expect(startButton(dialog({offer: devices, selectedID: "cuda"}))).not.toContain("disabled");
    expect(selectedProfile(offer([profile("rocm"), profile("cuda", {device_present: true})]), "")?.id).toBe("cuda");
  });

  it("shows why a device is blocked and does not let it be chosen", () => {
    const markup = dialog({offer: offer([profile("cuda", {blocked_reason: "needs glibc 2.39 <or newer>"}), profile("cpu")])});
    expect(markup).toContain("Needs glibc 2.39 &lt;or newer&gt;.");
    expect(markup).toMatch(/<input type="radio" id="vllmProfile-cuda"[^>]* disabled>/);
    expect(markup).toMatch(/<input type="radio" id="vllmProfile-cpu"[^>]* checked>/);
  });

  it("warns about a device that is missing but allows the install", () => {
    const markup = dialog({selectedID: "cuda"});
    expect(markup).toContain("No NVIDIA GPU was found. vLLM can be installed, but it cannot run models on this machine.");
    expect(startButton(markup)).not.toContain("disabled");
    expect(dialog({selectedID: "cpu"})).not.toContain("cannot run models");
  });
});

describe("installing without a signature", () => {
  const withoutOptIn = offer([profile("cpu", {blocked_reason: "turned off"})], false);

  it("starts nothing while it is turned off and leads to the setting", () => {
    const markup = dialog({offer: withoutOptIn});
    expect(startButton(markup)).toContain("disabled");
    expect(markup).toContain("data-vllm-settings");
  });

  it("explains who decides when the setting cannot be changed here", () => {
    expect(dialog({offer: withoutOptIn, settings: settingsAccess(management({enabled: false, reason: "never_enabled"}))})).toContain("data-vllm-open-backends");
    const locked = dialog({offer: withoutOptIn, settings: settingsAccess(management({enabled: false, locked: true, reason: "force_disabled"}))});
    expect(locked).toContain("force_disable_backend_management");
    expect(locked).not.toContain("data-vllm-settings");
    expect(locked).not.toContain("data-vllm-open-backends");
  });

  it("does not ask for it when the packages are signed", () => {
    const markup = dialog({offer: offer([profile("cuda", {trust: "tuf", device_present: true, recommended: true})], false)});
    expect(markup).not.toContain("turned off");
    expect(markup).not.toContain("public package indexes");
    expect(startButton(markup)).not.toContain("disabled");
  });
});

describe("nodes that cannot offer a choice", () => {
  it("names an outdated node and lets it install without a chosen device", () => {
    for (const type of ["node_update_required", "not_found", "companion_update_required"]) {
      const outdated = failedOffer(type, "raw message", "atlas");
      expect(outdated.kind).toBe("node_decides");
      expect(selectedProfile(outdated, "cuda")).toBeUndefined();
      const markup = dialog({offer: outdated, settings: "unknown"});
      expect(markup).toContain("on atlas is too old");
      expect(startButton(markup)).not.toContain("disabled");
    }
  });

  it("offers nothing after a failed signature check", () => {
    const markup = dialog({offer: failedOffer("backend_initialization_error", "signature rejected", "atlas")});
    expect(markup).toContain("signature rejected");
    expect(markup).not.toContain('type="radio"');
    expect(startButton(markup)).toContain("disabled");
  });
});

function ready(overrides: Partial<NodeStateBackend>): NodeStateBackend {
  return {id: "vllm", display_name: "vLLM", mode: "vllm", lifecycle_state: "ready", runtime_version: "0.36.0", loaded_models: [], ...overrides};
}

describe("what is installed", () => {
  it("never presents an unproven install as proven", () => {
    expect(installationText(ready({install_device: "cuda", install_device_missing: true, install_proof: "import"}))).toBe("vLLM 0.36.0 for CUDA. Installed, not proven to serve: no NVIDIA GPU was found.");
    expect(installationText(ready({install_device: "cpu", install_proof: "import"}))).toContain("not proven to serve");
    const unusable = installationText(ready({install_device: "cuda", install_device_unusable: true, install_proof: "import"}));
    expect(unusable).toContain("not proven to serve");
    expect(unusable).toContain("vLLM cannot use it. Check that the driver is 580 or newer");
    expect(installationText(ready({install_proof: "a proof from a newer node"}))).toContain("not proven to serve");
    expect(installationText(ready({install_proof: "serving"}))).not.toContain("not proven");
  });

  it("says for CUDA whether GGUF files can be loaded, and why not", () => {
    const markup = (overrides: Partial<NodeStateBackend>): string => SafeHTML.render(renderNodeStateSnapshot("atlas", {node_id: "atlas", backends: [ready({install_device: "cuda", install_proof: "import", ...overrides})], active_requests: []}, ""));
    expect(markup({gguf_plugin_version: "0.0.5"})).toContain("GGUF files: supported (experimental).");
    expect(markup({gguf_plugin_error: "no <matching> distribution"})).toContain("could not be added. no &lt;matching&gt; distribution");
    expect(markup({})).toContain("Install CUDA again");
    expect(markup({install_device: "cpu"})).not.toContain("GGUF");
  });

  it("does not repeat the device of install time once it knows the current one", () => {
    const markup = SafeHTML.render(renderNodeStateSnapshot("atlas", {node_id: "atlas", backends: [ready({install_device: "cuda", install_proof: "import", selected_profile: "cuda", detected_profile: "cpu"})], active_requests: []}, ""));
    expect(markup).not.toContain("Detected: cpu");
  });

  it("says in the dialog that the GPU was found but cannot be used, and still allows the install", () => {
    const markup = dialog({offer: offer([profile("rocm", {device_present: true, device_unusable: true, recommended: true}), profile("cpu", {recommended: false})])});
    expect(markup).toContain("Found, not usable");
    expect(markup).toContain("the router may open /dev/kfd");
    expect(markup).toContain("Installing again does not change that.");
    expect(startButton(markup)).not.toContain("disabled");
  });

  it("offers to change an installation and keeps a failed attempt visible", () => {
    const render = (backend: NodeStateBackend): string => SafeHTML.render(renderNodeStateSnapshot("atlas", {node_id: "atlas", backends: [backend], active_requests: []}, ""));
    const markup = render(ready({install_device: "cpu", install_proof: "import", last_install_error: "import <failed>"}));
    expect(markup).toMatch(/<button[^>]*data-vllm-install="atlas"[^>]*>Change installation<\/button>/);
    expect(markup).toContain("import &lt;failed&gt;");
    expect(render(ready({id: "koboldcpp", mode: "kobold"}))).not.toContain("data-vllm-install");
  });

  it("tells the installation in use apart from the one being prepared", () => {
    const markup = SafeHTML.render(renderNodeStateSnapshot("atlas", {node_id: "atlas", backends: [ready({lifecycle_state: "initializing", selected_profile: "rocm", install_device: "cpu", install_proof: "import"})], active_requests: []}, ""));
    expect(markup).toContain("vLLM 0.36.0 for CPU.");
    expect(markup).toContain("New installation: rocm");
    expect(markup).not.toContain("Profile: rocm");
  });

  it("says before the switch that the current installation is deleted", () => {
    expect(dialog({replacesInstallation: true})).toContain("The current installation is deleted once the new one is active and no model uses it.");
    expect(dialog()).not.toContain("is deleted");
  });
});
