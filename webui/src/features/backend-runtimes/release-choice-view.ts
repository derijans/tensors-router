import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import { formatCalendarDate } from "../../lib/format-time";
import type { BackendReleaseChoice, BackendReleasesResponse } from "../../types";
import { attributes } from "../../ui/attributes";
import { badge, badgeRow } from "../../ui/badge";
import { labelledToggle } from "../../ui/form";
import { optionElement } from "../../ui/select";
import { mutedText } from "../../ui/text";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";
import { filesMarkup } from "./backend-files-view";
import { type OfferedBuild, type ReleaseSelection, type ShownBuild, offeredBuilds, selectedBuild, shownBuildOf } from "./release-choice-data";

export interface InstallPlace {
  backendName: string;
  nodeName: string;
  versionInUse: string;
}

const requestsFinishFirst = "Running requests finish first.";

export function switchText(place: InstallPlace, version: string): string {
  const change = place.versionInUse ? `${place.nodeName} switches from ${place.versionInUse} to ${version}.` : `${place.nodeName} starts to use ${version}.`;
  return `${change} ${requestsFinishFirst}`;
}

export function installConfirmationMarkup(place: InstallPlace, shown: ShownBuild, note: string): SafeHTML {
  return dialogForm(`Install ${place.backendName} ${shown.version}?`, html`
    <p>${switchText(place, shown.version)}</p>
    ${note ? mutedText(note, "p") : emptyHTML}
    ${shownBuildMarkup(shown)}
  `, [submitButton(installLabel(shown.signed))]);
}

export function releaseChoiceMarkup(place: InstallPlace, choices: BackendReleasesResponse, selection: ReleaseSelection, reason: string): SafeHTML {
  const title = `Choose a build of ${place.backendName}`;
  const offered = offeredBuilds(choices, selection.releaseID);
  if (offered.length === 0) {
    return dialogForm(title, mutedText("The source has no build for this node.", "p"), []);
  }
  const selected = selectedBuild(choices, selection);
  const shown = selected ? shownBuildOf(selected) : null;
  return dialogForm(title, html`
    ${reason ? mutedText(reason, "p") : emptyHTML}
    ${choices.releases.length > 0 ? releaseSelect(choices.releases, selection.releaseID) : emptyHTML}
    <fieldset id="backendBuilds" class="backend-builds" data-keeps-scroll>
      <legend>Build for ${place.nodeName}</legend>
      ${offered.map((candidate, index) => buildOption(candidate, index, candidate.key === selected?.key))}
    </fieldset>
    ${shown ? shownBuildMarkup(shown) : emptyHTML}
    ${activationToggle(place, selection.activate)}
  `, [submitButton(shown?.missingRuntime ? "Continue" : installLabel(shown?.signed ?? true), {"data-unavailable": !shown, disabled: !shown})]);
}

export function activationToggle(place: InstallPlace, checked: boolean): SafeHTML {
  const replaced = place.versionInUse ? ` instead of ${place.versionInUse}` : "";
  return html`
    ${labelledToggle({id: "backendActivateToggle", name: "activate"}, checked, `Use it after the install${replaced}`)}
    ${mutedText(requestsFinishFirst, "p")}
  `;
}

export function installLabel(signed: boolean): string {
  return signed ? "Install" : "Install unsigned build";
}

function shownBuildMarkup(shown: ShownBuild): SafeHTML {
  return html`
    ${shown.signed ? emptyHTML : html`<p class="dialog-warning">This build is not signed. Its SHA-256 comes from GitHub, so only GitHub vouches for the files. Install it only if you trust that release.</p>`}
    <div class="backend-shown-build">
      <p>${releaseText(shown)}${shown.label ? `, build ${shown.label}` : ""}</p>
      ${shown.rolling ? mutedText('A rolling build has no fixed version: the project replaces its file from time to time. "Check for update" tells you when there is a new one.', "p") : emptyHTML}
      ${filesMarkup(shown.files)}
    </div>
  `;
}

function releaseText(shown: ShownBuild): SafeHTML {
  const date = shown.publishedAt ? formatCalendarDate(shown.publishedAt) : "";
  return shown.rolling
    ? html`Rolling build <strong>${shown.version}</strong>${date ? `, file of ${date}` : ""}`
    : html`Release <strong>${shown.version}</strong>${date ? `, released ${date}` : ""}`;
}

function releaseSelect(releases: readonly BackendReleaseChoice[], selectedID: string): SafeHTML {
  return html`<label>Release<select id="backendReleaseSelect" name="release">${releases.map(release => optionElement(release.release_id, releaseLabel(release), release.release_id === selectedID))}</select></label>`;
}

function releaseLabel(release: BackendReleaseChoice): string {
  const published = release.published_at ? ` · ${formatCalendarDate(release.published_at)}` : "";
  return `${release.version}${published}${release.prerelease ? " · prerelease" : ""}`;
}

function buildOption(offered: OfferedBuild, index: number, checked: boolean): SafeHTML {
  const {build, release, rolling} = offered;
  const radio = html`<input type="radio"${attributes({id: `backendBuild-${index}`, name: "build", value: offered.key, checked, disabled: Boolean(build.problem)})}>`;
  const date = rolling && release.published_at ? `, file of ${formatCalendarDate(release.published_at)}` : "";
  return html`
    <label class="backend-build-option">
      ${radio}
      <span class="backend-build-name">
        ${badgeRow(html`<strong>${build.label || build.file_name}</strong>${buildBadges(offered)}`)}
        ${build.label ? mutedText(`${build.file_name}${date}`, "small") : emptyHTML}
        ${build.problem ? html`<small class="error-text">${build.problem}</small>` : emptyHTML}
      </span>
    </label>
  `;
}

function buildBadges({build, rolling}: OfferedBuild): SafeHTML {
  return html`
    ${build.recommended ? badge("Recommended", "success") : emptyHTML}
    ${rolling ? badge("Rolling build", "info") : emptyHTML}
    ${build.signed ? badge("Signed", "success") : badge("Not signed", "warning")}
    ${build.recognized ? emptyHTML : badge("Unknown file name", "warning")}
    ${build.missing_runtime ? badge("Needs extra steps", "warning") : emptyHTML}
  `;
}
