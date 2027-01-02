import { formatBytes } from "../../../lib/format-bytes";
import { type SafeHTML, emptyHTML, html } from "../../../lib/safe-html";
import type { ConversionDownload, ConversionLine, WaitingConversion } from "../../../types";
import { attributeFlag, attributes } from "../../../ui/attributes";
import { button, buttonStrip } from "../../../ui/buttons";
import { labelledToggle } from "../../../ui/form";
import { progressBar } from "../../../ui/progress";
import { errorAlert, mutedText } from "../../../ui/text";
import { dialogForm, submitButton } from "../../backend-runtimes/backend-dialog-frame-view";
import { formatGuide, formatListID } from "./format-guide-view";
import { type ConversionModel, type LineGroup, canConvert, groupedLines, missingFiles, modelIsChecked, namesOneFile, shownProblems, waitingText } from "./vllm-conversion-data";

export function loadingConversionMarkup(configID: string): SafeHTML {
  return dialogForm(title(configID), mutedText("Reading the config…", "p"), []);
}

export function conversionMarkup(model: ConversionModel, openSections: ReadonlySet<string>): SafeHTML {
  const {form, preview} = model;
  const downloads = form.choice === "download";
  const ready = canConvert(model);
  return dialogForm(title(model.configID), html`
    ${modelChoice(model)}
    ${model.error ? errorAlert(model.error) : emptyHTML}
    ${preview.blockers.length > 0 && modelIsChecked(model) ? errorAlert(preview.blockers.map(blocker => html`<div>${blocker.message}</div>`)) : emptyHTML}
    ${incompatibleNotice(model)}
    ${formatGuide(preview.guide, openSections.has(formatListID))}
    <label><span>New name</span><input${attributes({id: "conversionName", name: "name", value: form.name, required: true, maxlength: 120, autocomplete: "off"})}></label>
    ${preview.warnings.map(warning => html`<p class="dialog-warning">${warning}</p>`)}
    ${groupedLines(preview.report).map(group => lineGroup(group, form.confirmedLosses, openSections))}
    ${mutedText("The old config and its model file are not changed. Lending links, guardian settings, benchmarks and statistics stay with the old config.", "p")}
  `, [submitButton(downloads ? "Download and create" : "Create config", {"data-unavailable": !ready, disabled: !ready})]);
}

function title(configID: string): string {
  return `Convert ${configID} to vLLM`;
}

function modelChoice(model: ConversionModel): SafeHTML {
  const {form, opened} = model;
  const unusable = opened.model.usable ? "" : opened.model.problems.map(problem => problem.message).join(" ");
  return html`
    <fieldset class="vllm-devices">
      <legend>Model</legend>
      ${choice("choice", "existing", form.choice === "existing", "Use the model file I have", fileName(opened.model.path), unusable)}
      ${form.choice === "existing" ? existingFileFields(model) : emptyHTML}
      ${choice("choice", "download", form.choice === "download", "Download a model", "The router downloads the model of a Hugging Face link and creates the config when it is complete.", downloaderProblem(model))}
      ${form.choice === "download" ? downloadFields(model) : emptyHTML}
    </fieldset>
  `;
}

function downloaderProblem(model: ConversionModel): string {
  const {downloader} = model.opened;
  return downloader.available ? "" : `Not possible: ${downloader.reason || "the downloader of this node is not available"}`;
}

function choice(name: string, value: string, checked: boolean, label: string, explanation: string, problem: string): SafeHTML {
  return html`
    <label class="vllm-device">
      <input${attributes({type: "radio", id: `conversion-${name}-${value}`, name, value, checked, disabled: problem !== ""})}>
      <span class="vllm-device-text">
        <strong>${label}</strong>
        ${mutedText(explanation, "small")}
        ${problem ? html`<small class="error-text">${problem}</small>` : emptyHTML}
      </span>
    </label>
  `;
}

function existingFileFields(model: ConversionModel): SafeHTML {
  const {form} = model;
  return html`
    <div class="conversion-fields">
      <p>vLLM needs the config and the tokenizer of the original model. Each model keeps its own files.</p>
      ${choice("source", "repository", form.source === "repository", "Hugging Face", "Only the small files are fetched, never the model.", downloaderProblem(model))}
      ${form.source === "repository" ? repositoryFields(model) : emptyHTML}
      ${choice("source", "upload", form.source === "upload", "Upload", "Choose the files from your computer.", "")}
      ${form.source === "upload" ? uploadFields(model) : emptyHTML}
    </div>
  `;
}

function repositoryFields(model: ConversionModel): SafeHTML {
  const {form, files, originals} = model;
  return html`
    <div class="conversion-fields">
      <label><span>Repository of the original model</span><input${attributes({id: "conversionRepository", name: "repository", value: form.repository, placeholder: "owner/name", autocomplete: "off"})}></label>
      ${originals.length > 1 ? buttonStrip(originals.map(original => button(original, {"data-conversion-original": original}))) : emptyHTML}
      ${tokenField(model)}
      ${buttonStrip([
        button(model.busy || "Check", {id: "conversionCheck", "data-conversion-check": true, disabled: model.busy !== ""}),
        button("Search by file name", {id: "conversionSearch", "data-conversion-search": true, disabled: model.busy !== "", title: "Sends the name of the model file to Hugging Face"})
      ])}
      ${model.searched && originals.length === 0 ? mutedText("Nothing was found. Enter the repository by hand, or upload the files.", "p") : emptyHTML}
      ${files ? checkedFiles(model) : emptyHTML}
    </div>
  `;
}

function uploadFields(model: ConversionModel): SafeHTML {
  return html`
    <div class="conversion-fields">
      <label><span>Files</span><input type="file" id="conversionFiles" name="files" multiple accept=".json,.model,.txt,.jinja"${attributeFlag("disabled", model.busy !== "")}></label>
      ${model.busy ? mutedText(model.busy, "p") : emptyHTML}
      ${model.files || model.refusedFiles.length > 0 ? checkedFiles(model) : emptyHTML}
    </div>
  `;
}

function checkedFiles(model: ConversionModel): SafeHTML {
  const {preview, refusedFiles} = model;
  return html`
    <ul class="conversion-files">
      ${preview.files.map(file => html`<li><code>${file.name}</code> ${mutedText(formatBytes(file.size))}</li>`)}
      ${missingFiles(preview.files).map(file => html`<li><code>${file.name}</code> ${mutedText(`missing: ${file.note}`)}</li>`)}
      ${refusedFiles.map(refusal => html`<li class="error-text">${refusal}</li>`)}
    </ul>
  `;
}

function downloadFields(model: ConversionModel): SafeHTML {
  const {form, preview} = model;
  return html`
    <div class="conversion-fields">
      <label><span>Hugging Face link</span><input${attributes({id: "conversionLink", name: "link", value: form.link, placeholder: "https://huggingface.co/owner/name", autocomplete: "off"})}></label>
      ${tokenField(model)}
      ${buttonStrip([button(model.busy || "Check", {id: "conversionCheck", "data-conversion-check": true, disabled: model.busy !== ""})])}
      ${preview.download ? downloadFacts(model, preview.download) : emptyHTML}
    </div>
  `;
}

function downloadFacts(model: ConversionModel, download: ConversionDownload): SafeHTML {
  const suggestedShare = model.preview.memory_share;
  return html`
    <p><strong>${download.repository}</strong> ${mutedText(`commit ${download.commit.slice(0, 7)}`)}</p>
    <p>${download.format}. Size ${formatBytes(download.total_bytes)}. Free ${formatBytes(download.free_bytes)}.</p>
    ${namesOneFile(model.form.link) ? html`<p class="dialog-note">The link names one file. The whole repository is downloaded.</p>` : emptyHTML}
    ${download.duplicate_bytes ? html`<p class="dialog-note">${formatBytes(download.duplicate_bytes)} of it are a second copy of the weights that vLLM does not need.</p>` : emptyHTML}
    ${download.marked_unsafe ? labelledToggle({id: "conversionUnsafe", name: "confirmUnsafe"}, model.form.confirmUnsafe, "Hugging Face has not marked this repository as safe. Download it anyway.") : emptyHTML}
    ${suggestedShare ? html`<label><span>Share of the system memory for vLLM, 0.05 to 1</span><input${attributes({id: "conversionMemory", name: "memoryShare", type: "number", min: "0.05", max: "1", step: "0.01", value: model.form.memoryShare || String(suggestedShare)})}></label>` : emptyHTML}
  `;
}

function tokenField(model: ConversionModel): SafeHTML {
  const note = model.opened.downloader.token_configured ? "The token of this node is used if this stays empty." : "Only needed if access is restricted. It is not stored.";
  return html`<label><span>Hugging Face token</span><input${attributes({id: "conversionToken", name: "token", type: "password", value: model.form.token, autocomplete: "off"})}>${mutedText(note, "small")}</label>`;
}

function incompatibleNotice(model: ConversionModel): SafeHTML {
  const problems = shownProblems(model);
  if (problems.length === 0 || model.form.choice === "existing" && !model.opened.model.usable) {
    return emptyHTML;
  }
  return html`
    <div class="dialog-warning" role="alert">
      <strong>Incompatible model</strong>
      ${problems.map(problem => html`<p>${withoutPrefix(problem.message)}</p>`)}
      ${labelledToggle({id: "conversionAllow", name: "allowIncompatible"}, model.form.allowIncompatible, "Convert anyway")}
    </div>
  `;
}

function withoutPrefix(message: string): string {
  const text = message.replace(/^incompatible model: /, "");
  return text.charAt(0).toUpperCase() + text.slice(1);
}

function lineGroup(group: LineGroup, confirmed: readonly string[], openSections: ReadonlySet<string>): SafeHTML {
  const id = `conversion-lines-${group.group}`;
  const lines = html`<ul class="conversion-lines">${group.lines.map(line => lineEntry(line, confirmed))}</ul>`;
  const heading = `${group.title} (${group.lines.length})`;
  return group.open
    ? html`<section id="${id}"><h3>${heading}</h3>${lines}</section>`
    : html`<details id="${id}"${attributeFlag("open", openSections.has(id))}><summary>${heading}</summary>${lines}</details>`;
}

function lineEntry(line: ConversionLine, confirmed: readonly string[]): SafeHTML {
  const values = [line.old, line.new].filter(value => value !== undefined && value !== "");
  const change = line.group === "changed" && values.length === 2 ? values.join(" → ") : values.at(-1);
  const text = html`<code>${line.field}</code>${change ? html` ${mutedText(change)}` : emptyHTML}${line.note ? html`<br>${line.note}` : emptyHTML}`;
  return html`<li>${line.needs_confirmation ? labelledToggle({id: `conversionLoss-${line.field}`, name: "confirmedLosses", value: line.field}, confirmed.includes(line.field), text) : text}</li>`;
}

export function waitingMarkup(waiting: WaitingConversion, canLoad: boolean): SafeHTML {
  const finished = waiting.state === "done";
  return dialogForm(title(waiting.source), html`
    <p><strong>${waiting.name}</strong> ${mutedText(waiting.repository)}</p>
    ${finished ? emptyHTML : progressBar(waiting.completed_bytes, waiting.total_bytes, {"aria-label": `Download progress for ${waiting.repository}`})}
    ${finished ? html`<p>The new config was created.</p>` : html`<p>${formatBytes(waiting.completed_bytes)} of ${formatBytes(waiting.total_bytes)}, ${waitingText(waiting)}</p>`}
    ${finished ? emptyHTML : mutedText("The config is created when the download is complete. You can close this window.", "p")}
  `, finished ? loadButton(waiting.name, canLoad) : waitingButtons(waiting), "Close");
}

export function createdMarkup(source: string, name: string, canLoad: boolean): SafeHTML {
  return dialogForm(title(source), html`<p>The new config <strong>${name}</strong> was created. ${source} is unchanged.</p>`, loadButton(name, canLoad), "Close");
}

function loadButton(name: string, canLoad: boolean): SafeHTML[] {
  return canLoad ? [button("Load", {id: "conversionLoad", class: "primary", "data-conversion-load": name})] : [];
}

function waitingButtons(waiting: WaitingConversion): SafeHTML[] {
  const pause = waiting.state === "downloading" && waiting.job_id ? [button("Pause", {id: "conversionPause", "data-conversion-job": "pause"})] : [];
  const resume = (waiting.state === "paused" || waiting.state === "failed") && waiting.job_id ? [button("Resume", {id: "conversionResume", "data-conversion-job": "resume"})] : [];
  return [...pause, ...resume, button("Cancel download", {id: "conversionCancel", "data-conversion-cancel": true})];
}

export function waitingNotices(waiting: readonly WaitingConversion[]): SafeHTML {
  return html`${waiting.map(conversion => html`
    <div class="inventory-notice">
      <strong>${conversion.name}</strong> (${conversion.node_id}): ${waitingText(conversion)}
      ${button("Show", {"data-waiting-conversion": conversion.id, "data-waiting-node": conversion.node_id})}
    </div>
  `)}`;
}

function fileName(path: string): string {
  return path.split(/[\\/]/).at(-1) ?? path;
}
