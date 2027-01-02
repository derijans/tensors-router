import type { ConversionFile, ConversionLine, ConversionPreview, ConversionRequest, Model, NodeInventory, WaitingConversion } from "../../../types";
import { parseModelLink } from "../../downloads/model-link-data";

export type ModelChoice = "" | "existing" | "download";
export type FilesSource = "repository" | "upload";

export interface ConversionForm {
  choice: ModelChoice;
  source: FilesSource;
  repository: string;
  link: string;
  token: string;
  name: string;
  memoryShare: string;
  confirmedLosses: string[];
  allowIncompatible: boolean;
  confirmUnsafe: boolean;
}

export interface CheckedFiles {
  draftID: string;
  from: string;
}

export interface ConversionModel {
  nodeID: string;
  configID: string;
  form: ConversionForm;
  opened: ConversionPreview;
  preview: ConversionPreview;
  files: CheckedFiles | null;
  refusedFiles: string[];
  originals: string[];
  searched: boolean;
  busy: string;
  error: string;
}

export function conversionOffered(model: Model, nodes: readonly NodeInventory[]): boolean {
  const node = nodes.find(candidate => candidate.node_id === model.node_id);
  return node?.vllm?.ready === true && model.has_llm && (model.backend_mode === "kobold" || model.backend_mode === "llama_sdcpp");
}

export function openedConversion(nodeID: string, configID: string, opened: ConversionPreview): ConversionModel {
  const fits = opened.model.usable && opened.model.problems.length === 0;
  const source: FilesSource = opened.downloader.available ? "repository" : "upload";
  return {
    nodeID,
    configID,
    opened,
    preview: opened,
    files: null,
    refusedFiles: [],
    originals: opened.originals,
    searched: false,
    busy: "",
    error: "",
    form: {
      choice: fits ? "existing" : "",
      source,
      repository: opened.originals[0] ?? "",
      link: "",
      token: "",
      name: opened.name,
      memoryShare: "",
      confirmedLosses: [],
      allowIncompatible: false,
      confirmUnsafe: false
    }
  };
}

export function asksForSameModel(before: ConversionForm, after: ConversionForm): boolean {
  if (before.choice !== after.choice) {
    return false;
  }
  return after.choice === "download" ? before.link === after.link : before.source === after.source && before.repository === after.repository;
}

export function changedConversion(model: ConversionModel, form: ConversionForm): ConversionModel {
  return asksForSameModel(model.form, form)
    ? {...model, form}
    : {...model, form: {...form, allowIncompatible: false, confirmUnsafe: false}, preview: model.opened, files: null, refusedFiles: [], error: ""};
}

export function modelIsChecked(model: ConversionModel): boolean {
  return model.form.choice === "download" ? model.preview.download !== undefined : model.files !== null;
}

export function shownProblems(model: ConversionModel): ConversionPreview["incompatible"] {
  if (model.form.choice === "") {
    return [];
  }
  return model.form.choice === "existing" && !modelIsChecked(model) ? model.opened.model.problems : model.preview.incompatible;
}

export function unconfirmedLosses(model: ConversionModel): string[] {
  return model.preview.report
    .filter(line => line.needs_confirmation && !model.form.confirmedLosses.includes(line.field))
    .map(line => line.field);
}

export function canConvert(model: ConversionModel): boolean {
  return model.form.choice !== "" &&
    model.busy === "" &&
    modelIsChecked(model) &&
    model.preview.blockers.length === 0 &&
    model.form.name.trim() !== "" &&
    (shownProblems(model).length === 0 || model.form.allowIncompatible) &&
    (!model.preview.download?.marked_unsafe || model.form.confirmUnsafe) &&
    unconfirmedLosses(model).length === 0;
}

export function conversionRequest(model: ConversionModel): ConversionRequest {
  const {form, preview} = model;
  const share = Number(form.memoryShare);
  return {
    node_id: model.nodeID,
    config: model.configID,
    config_sha256: model.opened.config_sha256,
    name: form.name.trim(),
    confirmed_losses: form.confirmedLosses,
    allow_incompatible: form.allowIncompatible,
    ...(form.choice === "existing" && model.files ? {draft_id: model.files.draftID} : {}),
    ...(form.choice === "download" && preview.download ? {
      repository: preview.download.repository,
      revision: preview.download.commit,
      confirm_unsafe: form.confirmUnsafe,
      ...(share > 0 ? {memory_share: share} : {}),
      ...(form.token ? {token: form.token} : {})
    } : {})
  };
}

export function repositoryRequest(model: ConversionModel): ConversionRequest {
  const {form} = model;
  const {repository, revision} = parseModelLink(form.choice === "download" ? form.link : form.repository);
  return {
    node_id: model.nodeID,
    config: model.configID,
    repository,
    ...(revision ? {revision} : {}),
    ...(form.token ? {token: form.token} : {})
  };
}

export function namesOneFile(link: string): boolean {
  return parseModelLink(link).file !== "";
}

export interface LineGroup {
  group: ConversionLine["group"];
  title: string;
  lines: ConversionLine[];
  open: boolean;
}

export function groupedLines(report: readonly ConversionLine[]): LineGroup[] {
  const groups: Omit<LineGroup, "lines">[] = [
    {group: "changed", title: "Changed", open: true},
    {group: "lost", title: "Lost", open: true},
    {group: "kept", title: "Kept", open: false},
    {group: "unneeded", title: "Not needed", open: false}
  ];
  return groups
    .map(entry => ({...entry, lines: report.filter(line => line.group === entry.group)}))
    .filter(entry => entry.lines.length > 0);
}

export const fileHints: readonly {name: string; note: string}[] = [
  {name: "config.json", note: "required"},
  {name: "tokenizer.json", note: "required, or tokenizer.model"},
  {name: "tokenizer_config.json", note: "without it chat requests may fail"}
];

export function missingFiles(files: readonly ConversionFile[]): readonly {name: string; note: string}[] {
  const has = (name: string): boolean => files.some(file => file.name === name);
  return fileHints.filter(hint => !has(hint.name) && !(hint.name === "tokenizer.json" && has("tokenizer.model")));
}

export function waitingText(waiting: WaitingConversion): string {
  const percent = waiting.total_bytes > 0 ? Math.floor(waiting.completed_bytes / waiting.total_bytes * 100) : 0;
  switch (waiting.state) {
    case "starting":
      return "preparing the download";
    case "downloading":
      return `download ${percent} %`;
    case "paused":
      return `download paused at ${percent} %`;
    case "failed":
      return `stopped: ${waiting.error || "the download failed"}`;
    case "done":
      return "created";
  }
}

export function unfinished(waiting: readonly WaitingConversion[]): WaitingConversion[] {
  return waiting.filter(conversion => conversion.state !== "done");
}
