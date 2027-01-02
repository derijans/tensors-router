import { downloadJobAction } from "../../../api/downloads-api";
import { applyConversion, cancelWaitingConversion, previewConversion, startConversionDraft, uploadConversionFile } from "../../../api/vllm-conversion-api";
import { errorMessage } from "../../../lib/errors";
import type { SafeHTML } from "../../../lib/safe-html";
import { state } from "../../../state/app-state";
import type { ConversionResult, Model, WaitingConversion } from "../../../types";
import { backendRuntimesElements } from "../../backend-runtimes/backend-runtimes-elements";
import { type BackendDialog, backendDialogShows, closeBackendDialog, openBackendDialog, renderBackendDialog } from "../../backend-runtimes/backend-runtimes-dialog";
import { formChecked, formText } from "../../backend-runtimes/form-values";
import { refreshInventory } from "../../shell/refresh";
import { runTask } from "../../shell/tasks";
import { loadSelectedConfig } from "../model-actions";
import { type ConversionForm, type ConversionModel, asksForSameModel, changedConversion, conversionRequest, openedConversion, repositoryRequest } from "./vllm-conversion-data";
import { conversionMarkup, createdMarkup, loadingConversionMarkup, waitingMarkup } from "./vllm-conversion-view";
import { loadWaitingConversions, watchWaitingConversions } from "./waiting-conversions";

export async function openConversion(nodeID: string, configID: string): Promise<void> {
  const loading: BackendDialog = {content: loadingConversionMarkup(configID)};
  openBackendDialog(loading);
  try {
    const opened = await previewConversion({node_id: nodeID, config: configID});
    if (backendDialogShows(loading)) {
      showConversion(openedConversion(nodeID, configID, opened));
    }
  } catch (error) {
    if (backendDialogShows(loading)) {
      closeBackendDialog();
    }
    throw error;
  }
}

function showConversion(first: ConversionModel): void {
  let model = first;
  const dialog: BackendDialog = {
    content: conversionMarkup(model, new Set()),
    submitLabel: "Creating the config…",
    changed: form => {
      const files = takeChosenFiles(form);
      update(changedConversion(model, readForm(form, model)));
      if (files.length > 0) {
        void uploadFiles(files);
      }
    },
    clicked: button => {
      const form = button.form;
      if (!form) {
        return;
      }
      if (button.dataset.conversionOriginal) {
        update(changedConversion(model, {...readForm(form, model), repository: button.dataset.conversionOriginal}));
      } else if (button.dataset.conversionCheck !== undefined) {
        update(changedConversion(model, readForm(form, model)));
        void check();
      } else if (button.dataset.conversionSearch !== undefined) {
        void search();
      }
    },
    submit: async form => {
      model = changedConversion(model, readForm(form, model));
      const result = await applyConversion(conversionRequest(model));
      if (backendDialogShows(dialog)) {
        showResult(model.configID, result);
      }
      await refreshInventory();
    }
  };

  function update(next: ConversionModel): void {
    model = next;
    if (backendDialogShows(dialog)) {
      renderBackendDialog(conversionMarkup(model, openSections()));
    }
  }

  async function busy(label: string, work: () => Promise<ConversionModel>): Promise<void> {
    const asked = model.form;
    update({...model, busy: label, error: ""});
    try {
      const answered = await work();
      update({...(asksForSameModel(asked, model.form) ? answered : model), busy: ""});
    } catch (error) {
      update({...model, busy: "", error: errorMessage(error)});
    }
  }

  function check(): Promise<void> {
    return busy("Checking…", async () => {
      const request = repositoryRequest(model);
      if (model.form.choice === "download") {
        const preview = await previewConversion(request);
        return {...model, preview};
      }
      const draft = await startConversionDraft(request);
      return withDraft(draft.id, request.repository ?? "", []);
    });
  }

  async function withDraft(draftID: string, from: string, refusedFiles: string[]): Promise<ConversionModel> {
    const preview = await previewConversion({node_id: model.nodeID, config: model.configID, draft_id: draftID});
    return {...model, preview, files: {draftID, from}, refusedFiles};
  }

  function uploadFiles(files: readonly File[]): Promise<void> {
    return busy("Uploading…", async () => {
      const draftID = model.files?.draftID ?? (await startConversionDraft({node_id: model.nodeID})).id;
      const refusals: string[] = [];
      for (const file of files) {
        await uploadConversionFile(model.nodeID, draftID, file).catch((error: unknown) => refusals.push(errorMessage(error)));
      }
      return withDraft(draftID, "upload", refusals);
    });
  }

  function search(): Promise<void> {
    return busy("Searching…", async () => {
      const {originals} = await previewConversion({node_id: model.nodeID, config: model.configID, search_by_file_name: true});
      const [only] = originals;
      const found = {...model, originals, searched: true};
      return only && originals.length === 1 ? changedConversion(found, {...found.form, repository: only}) : found;
    });
  }

  openBackendDialog(dialog);
}

function readForm(form: HTMLFormElement, model: ConversionModel): ConversionForm {
  const values = new FormData(form);
  const shown = (field: keyof ConversionForm): boolean => form.elements.namedItem(field) !== null;
  const text = (field: "repository" | "link" | "token" | "name" | "memoryShare"): string => shown(field) ? formText(values, field) : model.form[field];
  const choice = formText(values, "choice");
  const source = formText(values, "source");
  return {
    choice: choice === "existing" || choice === "download" ? choice : model.form.choice,
    source: source === "repository" || source === "upload" ? source : model.form.source,
    repository: text("repository"),
    link: text("link"),
    token: text("token"),
    name: text("name"),
    memoryShare: text("memoryShare"),
    confirmedLosses: values.getAll("confirmedLosses").filter((value): value is string => typeof value === "string"),
    allowIncompatible: formChecked(values, "allowIncompatible"),
    confirmUnsafe: formChecked(values, "confirmUnsafe")
  };
}

function takeChosenFiles(form: HTMLFormElement): File[] {
  const input = form.elements.namedItem("files");
  if (!(input instanceof HTMLInputElement)) {
    return [];
  }
  const files = [...input.files ?? []];
  input.value = "";
  return files;
}

function openSections(): Set<string> {
  return new Set([...backendRuntimesElements.dialogBody.querySelectorAll("details[open][id]")].map(section => section.id));
}

function showResult(source: string, result: ConversionResult): void {
  if (result.waiting) {
    showWaiting(result.waiting);
  } else {
    showCreated(source, result);
  }
}

export function openWaitingConversion(nodeID: string, waitingID: string): void {
  const waiting = state.models.waitingConversions.find(conversion => conversion.node_id === nodeID && conversion.id === waitingID);
  if (waiting) {
    showWaiting(waiting);
  }
}

function showWaiting(first: WaitingConversion): void {
  let waiting = first;
  const markup = (): SafeHTML => waitingMarkup(waiting, configInInventory(waiting.node_id, waiting.name) !== undefined);
  const dialog: BackendDialog = {
    content: markup(),
    clicked: button => {
      const action = button.dataset.conversionJob;
      if (button.dataset.conversionLoad) {
        loadConverted(waiting.node_id, button.dataset.conversionLoad);
      } else if (button.dataset.conversionCancel !== undefined) {
        runTask(async () => {
          await cancelWaitingConversion(waiting.node_id, waiting.id);
          closeBackendDialog();
          await refreshInventory();
        }, `conversion-cancel-${waiting.id}`, "backends", "Cancelling the download…");
      } else if ((action === "pause" || action === "resume") && waiting.job_id) {
        const jobID = waiting.job_id;
        runTask(async () => {
          await downloadJobAction(waiting.node_id, jobID, action);
          await loadWaitingConversions(state.inventory?.nodes ?? []);
          follow(state.models.waitingConversions);
        }, `conversion-${action}-${waiting.id}`, "backends", "Changing the download…");
      }
    }
  };

  function follow(all: readonly WaitingConversion[]): void {
    if (!backendDialogShows(dialog)) {
      watchWaitingConversions(null);
      return;
    }
    waiting = all.find(conversion => conversion.id === waiting.id) ?? waiting;
    renderBackendDialog(markup());
  }

  openBackendDialog(dialog);
  watchWaitingConversions(follow);
}

function showCreated(source: string, created: ConversionResult): void {
  openBackendDialog({
    content: createdMarkup(source, created.name, true),
    clicked: button => {
      if (button.dataset.conversionLoad) {
        loadConverted(created.node_id, button.dataset.conversionLoad);
      }
    }
  });
}

function configInInventory(nodeID: string, name: string): Model | undefined {
  return state.inventory?.models.find(model => model.node_id === nodeID && model.local_id === name);
}

function loadConverted(nodeID: string, name: string): void {
  closeBackendDialog();
  runTask(async () => {
    if (!configInInventory(nodeID, name)) {
      await refreshInventory();
    }
    await loadSelectedConfig(configInInventory(nodeID, name)?.public_id || name, refreshInventory);
  }, `model-load-${name}`, "webui", "Loading model…");
}
