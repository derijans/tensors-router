import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import { formatCalendarDate } from "../../lib/format-time";
import type { BackendBuildChoice, BackendReleaseChoice, BackendSource } from "../../types";
import { attributes } from "../../ui/attributes";
import { badge, badgeRow } from "../../ui/badge";
import { labelledToggle } from "../../ui/form";
import { optionElement } from "../../ui/select";
import { mutedText } from "../../ui/text";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";
import { filesMarkup } from "./backend-files-view";
import { type ReleaseSelection, type ShownBuild, selectedBuild, shownBuildOfRelease } from "./release-choice-data";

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

export function linkInstallMarkup(place: InstallPlace, source: BackendSource): SafeHTML {
  return dialogForm(`Install ${place.backendName} from the link?`, html`
    <p class="dialog-warning">This file is not signed. It is installed only when it has this SHA-256, which an admin entered. The program runs on ${place.nodeName}.</p>
    <p class="backend-path">Link <code>${source.link_url}</code></p>
    <p class="backend-path">SHA-256 <code>${source.link_sha256}</code></p>
    ${activationToggle(place, true)}
  `, [submitButton("Install")]);
}

export function releaseChoiceMarkup(place: InstallPlace, releases: readonly BackendReleaseChoice[], selection: ReleaseSelection, reason: string): SafeHTML {
  const title = `Choose a build of ${place.backendName}`;
  const selected = selectedBuild(releases, selection);
  if (!selected) {
    return dialogForm(title, mutedText("The source has no build for this node.", "p"), []);
  }
  const {release, build} = selected;
  const shown = build ? shownBuildOfRelease(release, build) : null;
  return dialogForm(title, html`
    ${reason ? mutedText(reason, "p") : emptyHTML}
    <label>Release<select id="backendReleaseSelect" name="release">${releases.map(candidate => optionElement(candidate.release_id, releaseLabel(candidate), candidate.release_id === release.release_id))}</select></label>
    <fieldset id="backendBuilds" class="backend-builds" data-keeps-scroll>
      <legend>Build for ${place.nodeName}</legend>
      ${release.builds.map((candidate, index) => buildOption(candidate, index, candidate === build))}
    </fieldset>
    ${shown ? shownBuildMarkup(shown) : emptyHTML}
    ${activationToggle(place, selection.activate)}
  `, [submitButton(installLabel(shown?.signed ?? true), {"data-unavailable": !shown, disabled: !shown})]);
}

function activationToggle(place: InstallPlace, checked: boolean): SafeHTML {
  const replaced = place.versionInUse ? ` instead of ${place.versionInUse}` : "";
  return html`
    ${labelledToggle({id: "backendActivateToggle", name: "activate"}, checked, `Use it after the install${replaced}`)}
    ${mutedText(requestsFinishFirst, "p")}
  `;
}

function installLabel(signed: boolean): string {
  return signed ? "Install" : "Install unsigned build";
}

function shownBuildMarkup(shown: ShownBuild): SafeHTML {
  const released = shown.publishedAt ? `, released ${formatCalendarDate(shown.publishedAt)}` : "";
  return html`
    ${shown.signed ? emptyHTML : html`<p class="dialog-warning">This build is not signed. Its SHA-256 comes from GitHub, so only GitHub vouches for the files. Install it only if you trust that release.</p>`}
    <div class="backend-shown-build">
      <p>Release <strong>${shown.version}</strong>${released}${shown.label ? `, build ${shown.label}` : ""}</p>
      ${filesMarkup(shown.files)}
    </div>
  `;
}

function releaseLabel(release: BackendReleaseChoice): string {
  const published = release.published_at ? ` · ${formatCalendarDate(release.published_at)}` : "";
  return `${release.version}${published}${release.prerelease ? " · prerelease" : ""}`;
}

function buildOption(build: BackendBuildChoice, index: number, checked: boolean): SafeHTML {
  const radio = html`<input type="radio"${attributes({id: `backendBuild-${index}`, name: "build", value: build.file_name, checked, disabled: Boolean(build.problem)})}>`;
  return html`
    <label class="backend-build-option">
      ${radio}
      <span class="backend-build-name">
        ${badgeRow(html`<strong>${build.label || build.file_name}</strong>${build.recommended ? badge("Recommended", "success") : emptyHTML}${build.signed ? badge("Signed", "success") : badge("Not signed", "warning")}${build.recognized ? emptyHTML : badge("Unknown file name", "warning")}`)}
        ${build.label ? mutedText(build.file_name, "small") : emptyHTML}
        ${build.problem ? html`<small class="error-text">${build.problem}</small>` : emptyHTML}
      </span>
    </label>
  `;
}
