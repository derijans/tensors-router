import { type SafeHTML, emptyHTML, html } from "../../lib/safe-html";
import type { BackendRuntimeOverview } from "../../types";
import { labelledToggle } from "../../ui/form";
import { optionElement } from "../../ui/select";
import { dialogForm, submitButton } from "./backend-dialog-frame-view";
import { type SourceFormValues, isBackendSourceKind, sourceKindLabels } from "./source-form-data";

export function sourceFormValues(backend: BackendRuntimeOverview): SourceFormValues {
  const {source} = backend;
  return {
    kind: source.kind,
    repositoryURL: source.repository_url ?? "",
    assetPattern: source.asset_pattern ?? "",
    includePrereleases: source.include_prereleases,
    linkURL: source.link_url ?? "",
    linkSHA256: source.link_sha256 ?? "",
    checkIntervalHours: String(source.check_interval_hours)
  };
}

export function sourceFormMarkup(backend: BackendRuntimeOverview, values: SourceFormValues): SafeHTML {
  return dialogForm(`Source of ${backend.display_name}`, html`
    <label>Where it comes from
      <select id="backendSourceKind" name="kind">${Object.entries(sourceKindLabels).map(([kind, label]) => optionElement(kind, label, kind === values.kind))}</select>
    </label>
    ${isBackendSourceKind(values.kind) ? kindFields(backend, values)[values.kind] : emptyHTML}
    <p class="dialog-note">Installed versions stay in the history when the source changes.</p>
  `, [submitButton("Save")]);
}

function kindFields(backend: BackendRuntimeOverview, values: SourceFormValues): Record<"official" | "github" | "link", SafeHTML> {
  return {
    official: html`
      <p class="dialog-note">Uses the signed update feed first. Builds that the feed does not name come from <code>${backend.official_repository}</code> and need your confirmation.</p>
      <label>Check for updates every (hours)<input id="backendSourceInterval" name="checkIntervalHours" type="number" min="1" max="8760" step="1" required value="${values.checkIntervalHours}"></label>
    `,
    github: html`
      <p class="dialog-warning">Releases of other repositories are not signed. You confirm every install, and updates are not checked.</p>
      <label>Repository<input id="backendSourceRepository" name="repositoryURL" type="url" required placeholder="https://github.com/owner/repository" value="${values.repositoryURL}"></label>
      <label>File name pattern (optional)<input id="backendSourcePattern" name="assetPattern" type="text" maxlength="200" autocomplete="off" placeholder="llama-*-win-cuda-*.zip" value="${values.assetPattern}"></label>
      ${labelledToggle({id: "backendSourcePrereleases", name: "includePrereleases"}, values.includePrereleases, "Include prereleases")}
    `,
    link: html`
      <p class="dialog-warning">Files behind a link are not signed. With a SHA-256, the router installs only the file that has it. Without one, nothing checks the file, and you confirm that at every install.</p>
      <label>Link<input id="backendSourceLink" name="linkURL" type="url" required pattern="https://.*" title="The link must start with https://" placeholder="https://example.com/llama-server.zip" value="${values.linkURL}"></label>
      <label>SHA-256 of the file (optional)<input id="backendSourceDigest" name="linkSHA256" type="text" pattern="\\s*[0-9a-fA-F]{64}\\s*" title="64 hexadecimal characters" autocomplete="off" spellcheck="false" value="${values.linkSHA256}"></label>
      <p class="dialog-note">Leave it empty when the project replaces the file behind the link from time to time. "Check for update" then tells you whether the file changed.</p>
    `
  };
}
