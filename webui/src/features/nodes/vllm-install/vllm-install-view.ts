import { type SafeHTML, emptyHTML, html } from "../../../lib/safe-html";
import type { BackendInstallProfile } from "../../../types";
import { attributes } from "../../../ui/attributes";
import { badge, badgeRow } from "../../../ui/badge";
import { button, linkButton } from "../../../ui/buttons";
import { errorAlert, mutedText } from "../../../ui/text";
import { dialogForm, submitButton } from "../../backend-runtimes/backend-dialog-frame-view";
import { type InstallOffer, type SettingsAccess, asSentence, canStartInstall, deviceName, diskSize, missingDeviceText, needsOptIn, selectedProfile, unusableDeviceText, unverifiedTrust } from "./vllm-install-data";

export interface VLLMInstallModel {
  nodeID: string;
  replacesInstallation: boolean;
  offer: InstallOffer;
  settings: SettingsAccess;
  selectedID: string;
}

const signedTrust = "tuf";

export function installLabel(replacesInstallation: boolean): string {
  return replacesInstallation ? "Change installation" : "Install vLLM";
}

export function loadingMarkup(nodeID: string, replacesInstallation: boolean): SafeHTML {
  return dialogForm(dialogTitle(nodeID, replacesInstallation), mutedText(`Checking what ${nodeID} can install…`, "p"), []);
}

export function vllmInstallMarkup(model: VLLMInstallModel): SafeHTML {
  const {nodeID, offer, replacesInstallation} = model;
  const selected = selectedProfile(offer, model.selectedID);
  const canStart = canStartInstall(offer, selected);
  return dialogForm(dialogTitle(nodeID, replacesInstallation), html`
    ${offerMarkup(nodeID, offer, selected)}
    ${needsOptIn(offer) ? html`<p class="dialog-warning">No signed or pinned vLLM packages are published for ${nodeID}. Installing from public package indexes is turned off, so nothing can be installed yet.</p>` : emptyHTML}
    ${selected ? selectionNotes(selected) : emptyHTML}
    ${replacesInstallation ? html`<p class="dialog-note">The current installation is deleted once the new one is active and no model uses it. Going back means installing again.</p>` : emptyHTML}
    ${settingsNote(model.settings)}
  `, [
    settingsButton(model.settings, needsOptIn(offer)),
    submitButton(installLabel(replacesInstallation), {"data-unavailable": !canStart, disabled: !canStart})
  ]);
}

function dialogTitle(nodeID: string, replacesInstallation: boolean): string {
  return replacesInstallation ? `Change the vLLM installation on ${nodeID}` : `Install vLLM on ${nodeID}`;
}

function offerMarkup(nodeID: string, offer: InstallOffer, selected: BackendInstallProfile | undefined): SafeHTML {
  switch (offer.kind) {
    case "devices":
      return html`
        <fieldset class="vllm-devices">
          <legend>Device on ${nodeID}</legend>
          ${offer.profiles.map(profile => deviceOption(profile, profile.id === selected?.id))}
        </fieldset>
      `;
    case "node_decides":
      return html`<p class="dialog-warning">${offer.reason}</p>`;
    case "unavailable":
      return errorAlert(`vLLM cannot be installed now: ${offer.reason}`, "backend-error");
  }
}

function deviceOption(profile: BackendInstallProfile, checked: boolean): SafeHTML {
  const blocked = Boolean(profile.blocked_reason);
  const radio = html`<input type="radio"${attributes({id: `vllmProfile-${profile.id}`, name: "profile", value: profile.id, checked, disabled: blocked})}>`;
  return html`
    <label class="vllm-device">
      ${radio}
      <span class="vllm-device-text">
        ${badgeRow(html`
          <strong>${deviceName(profile.device)}</strong>
          ${deviceBadge(profile)}
          ${profile.recommended ? badge("Recommended", "info") : emptyHTML}
          ${trustBadge(profile.trust)}
        `)}
        ${mutedText(profileFacts(profile), "small")}
        ${profile.blocked_reason ? html`<small class="error-text">${asSentence(profile.blocked_reason)}</small>` : emptyHTML}
      </span>
    </label>
  `;
}

function deviceBadge(profile: BackendInstallProfile): SafeHTML {
  if (!profile.device_present) {
    return badge("Not found", "warning");
  }
  return profile.device_unusable ? badge("Found, not usable", "warning") : badge("Found", "success");
}

function trustBadge(trust: string): SafeHTML {
  if (trust === signedTrust) {
    return badge("Signed", "success");
  }
  return trust === unverifiedTrust ? badge("Not verified", "danger") : badge(`Trust: ${trust}`, "neutral");
}

function profileFacts(profile: BackendInstallProfile): string {
  return [
    `vLLM ${profile.vllm_version}`,
    profile.id === profile.device ? "" : `profile ${profile.id}`,
    profile.download_bytes ? `download about ${diskSize(profile.download_bytes)}` : "",
    profile.installed_bytes ? `installed about ${diskSize(profile.installed_bytes)}` : "",
    profile.available_bytes === undefined ? "" : `${diskSize(profile.available_bytes)} free`
  ].filter(Boolean).join(" · ");
}

function selectionNotes(selected: BackendInstallProfile): SafeHTML {
  return html`
    ${selected.device_present ? emptyHTML : html`<p class="dialog-warning">${missingDeviceText(selected.device)}. vLLM can be installed, but it cannot run models on this machine.</p>`}
    ${selected.device_unusable ? html`<p class="dialog-warning">${unusableDeviceText(selected.device)} Installing again does not change that.</p>` : emptyHTML}
    ${selected.trust === unverifiedTrust ? html`<p class="dialog-warning">These packages come from public package indexes. Nothing checks them against a signed or pinned list.</p>` : emptyHTML}
  `;
}

function settingsNote(access: SettingsAccess): SafeHTML {
  switch (access) {
    case "editable":
      return emptyHTML;
    case "management_off":
      return html`<p class="dialog-note">Backend management is off on this node, so config.yaml decides whether packages without a signature are allowed, and which version and index are used. Turn management on to change that here. ${linkButton("Open the Backends tab", {"data-vllm-open-backends": true})}</p>`;
    case "locked":
      return html`<p class="dialog-note">config.yaml on this node locks the install settings (backend.force_disable_backend_management). They can only be changed there.</p>`;
    case "unknown":
      return html`<p class="dialog-note">The install settings of this node cannot be read here. Its config.yaml or its own database decides.</p>`;
  }
}

function settingsButton(access: SettingsAccess, needed: boolean): SafeHTML {
  return access === "editable" ? button(needed ? "Allow or change settings" : "Install settings", {id: "vllmInstallSettings", "data-vllm-settings": true}) : emptyHTML;
}
