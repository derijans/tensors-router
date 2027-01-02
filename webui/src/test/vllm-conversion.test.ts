import { describe, expect, it } from "vitest";
import { type ConversionModel, asksForSameModel, canConvert, changedConversion, conversionOffered, conversionRequest, openedConversion, repositoryRequest } from "../features/models/vllm-conversion/vllm-conversion-data";
import { conversionMarkup, waitingMarkup, waitingNotices } from "../features/models/vllm-conversion/vllm-conversion-view";
import { SafeHTML } from "../lib/safe-html";
import type { ConversionPreview, WaitingConversion } from "../types";
import { testModel, testNode } from "./factories";

const commit = "0123456789abcdef0123456789abcdef01234567";
const unusableFile = {code: "split_gguf", kind: "node", message: "This GGUF file is split into parts"};
const misreadModel = {code: "misread_weights", kind: "model", message: "incompatible model: vLLM reads the weights of this model type wrongly"};

function preview(overrides: Partial<ConversionPreview> = {}): ConversionPreview {
  return {
    node_id: "node-a",
    config: "qwen",
    config_sha256: "a".repeat(64),
    backend_mode: "kobold",
    name: "qwen-vllm",
    model: {path: "/models/qwen.Q4_K_M.gguf", usable: true, problems: []},
    files: [],
    downloader: {available: true, token_configured: false},
    originals: ["Qwen/Qwen3-0.6B"],
    report: [],
    incompatible: [],
    blockers: [],
    warnings: [],
    guide: {formats: [{id: "gguf_listed", title: "GGUF, listed model", text: "Works."}, {id: "awq", title: "AWQ", text: "Small."}], rule_of_thumb: "Use AWQ."},
    ...overrides
  };
}

function opened(overrides: Partial<ConversionPreview> = {}): ConversionModel {
  return openedConversion("node-a", "qwen", preview(overrides));
}

function withCheckedFiles(overrides: Partial<ConversionPreview> = {}): ConversionModel {
  const model = opened(overrides);
  return {...model, preview: preview({files: [{name: "config.json", size: 700}], ...overrides}), files: {draftID: "d1", from: "Qwen/Qwen3-0.6B"}};
}

function withCheckedDownload(overrides: Partial<ConversionPreview["download"]> = {}): ConversionModel {
  const model = changedConversion(opened(), {...opened().form, choice: "download", link: "https://huggingface.co/Qwen/Qwen3-0.6B", token: "hf_secret"});
  return {...model, preview: preview({download: {repository: "Qwen/Qwen3-0.6B", commit, format: "Full weights", total_bytes: 3e9, weight_bytes: 3e9, free_bytes: 9e9, ...overrides}})};
}

function dialog(model: ConversionModel, openSections: string[] = []): string {
  return SafeHTML.render(conversionMarkup(model, new Set(openSections)));
}

function submitIsDisabled(model: ConversionModel): boolean {
  return /<button[^>]*id="backendDialogSubmit"[^>]*>/.exec(dialog(model))?.[0].includes(" disabled") ?? false;
}

describe("offering the conversion", () => {
  const ready = {...testNode(), vllm: {ready: true}};

  it("needs a vLLM that is ready on the node that holds the config", () => {
    const model = testModel("qwen");
    expect(conversionOffered(model, [ready])).toBe(true);
    expect(conversionOffered(model, [{...testNode(), vllm: {ready: false}}])).toBe(false);
    expect(conversionOffered(model, [testNode()])).toBe(false);
    expect(conversionOffered(model, [testNode(), {...ready, node_id: "node-b"}])).toBe(false);
  });

  it("is made only for text models of KoboldCpp and llama.cpp", () => {
    expect(conversionOffered({...testModel("qwen"), backend_mode: "llama_sdcpp"}, [ready])).toBe(true);
    expect(conversionOffered({...testModel("qwen"), backend_mode: "vllm"}, [ready])).toBe(false);
    expect(conversionOffered({...testModel("flux"), has_llm: false, has_image: true}, [ready])).toBe(false);
  });
});

describe("choosing the model", () => {
  it("starts with the existing file, and with no choice if that file has a problem", () => {
    expect(opened().form.choice).toBe("existing");
    expect(opened({model: {path: "/m/a.gguf", usable: true, problems: [misreadModel]}}).form.choice).toBe("");
    expect(opened({model: {path: "/m/a.gguf", usable: false, problems: [unusableFile]}}).form.choice).toBe("");
  });

  it("offers the upload when the downloader of the node is missing", () => {
    const model = opened({downloader: {available: false, reason: "it is turned off", token_configured: false}});
    expect(model.form.source).toBe("upload");
    expect(dialog(model)).toContain("Not possible: it is turned off");
    expect(dialog(model)).toMatch(/<input[^>]*value="download"[^>]* disabled>/);
  });

  it("does not let a file be chosen that this node can never load", () => {
    const markup = dialog(opened({model: {path: "/m/a.gguf", usable: false, problems: [unusableFile]}}));
    expect(markup).toMatch(/<input[^>]*value="existing"[^>]* disabled>/);
    expect(markup).toContain("This GGUF file is split into parts");
    expect(markup).not.toContain("Convert anyway");
  });

  it("forgets the checked files and the override when another model is asked for", () => {
    const checked = withCheckedFiles();
    const allowed = {...checked, form: {...checked.form, allowIncompatible: true}};
    const renamed = changedConversion(allowed, {...allowed.form, name: "other"});
    expect(renamed.files?.draftID).toBe("d1");
    expect(renamed.form.allowIncompatible).toBe(true);
    const other = changedConversion(allowed, {...allowed.form, repository: "other/model"});
    expect(other.files).toBeNull();
    expect(other.form.allowIncompatible).toBe(false);
    expect(canConvert(other)).toBe(false);
  });

  it("notices when an answer belongs to an earlier question", () => {
    const {form} = withCheckedDownload();
    expect(asksForSameModel(form, {...form, name: "x", repository: "ignored/here"})).toBe(true);
    expect(asksForSameModel(form, {...form, link: "other/model"})).toBe(false);
    expect(asksForSameModel(form, {...form, choice: "existing"})).toBe(false);
  });
});

describe("allowing the conversion", () => {
  it("needs checked files, a name and no blocker", () => {
    expect(submitIsDisabled(opened())).toBe(true);
    expect(submitIsDisabled(withCheckedFiles())).toBe(false);
    const checked = withCheckedFiles();
    expect(canConvert({...checked, form: {...checked.form, name: "  "}})).toBe(false);
    expect(canConvert({...checked, busy: "Uploading…"})).toBe(false);
    const blocked = withCheckedFiles({blockers: [{code: "missing_tokenizer", message: "The tokenizer is missing"}]});
    expect(submitIsDisabled(blocked)).toBe(true);
    expect(dialog(blocked)).toContain("The tokenizer is missing");
  });

  it("asks for the override of an incompatible model", () => {
    const model = withCheckedFiles({incompatible: [misreadModel]});
    const markup = dialog(model);
    expect(markup).toContain("Incompatible model");
    expect(markup).toContain("VLLM reads the weights of this model type wrongly");
    expect(markup).not.toContain("incompatible model: ");
    expect(canConvert(model)).toBe(false);
    const allowed = {...model, form: {...model.form, allowIncompatible: true}};
    expect(canConvert(allowed)).toBe(true);
    expect(conversionRequest(allowed).allow_incompatible).toBe(true);
  });

  it("asks for every loss that needs a confirmation", () => {
    const model = withCheckedFiles({report: [
      {field: "mmproj", group: "lost", note: "Images stop working.", needs_confirmation: true},
      {field: "threads", group: "lost"}
    ]});
    expect(canConvert(model)).toBe(false);
    const confirmed = {...model, form: {...model.form, confirmedLosses: ["mmproj"]}};
    expect(canConvert(confirmed)).toBe(true);
    expect(conversionRequest(confirmed).confirmed_losses).toEqual(["mmproj"]);
  });

  it("asks before a repository is downloaded that is not marked as safe", () => {
    const model = withCheckedDownload({marked_unsafe: true});
    expect(canConvert(model)).toBe(false);
    expect(canConvert({...model, form: {...model.form, confirmUnsafe: true}})).toBe(true);
    expect(canConvert(withCheckedDownload())).toBe(true);
  });
});

describe("what the router is asked", () => {
  it("names the exact commit of a download", () => {
    const request = conversionRequest(withCheckedDownload());
    expect(request).toMatchObject({repository: "Qwen/Qwen3-0.6B", revision: commit, config_sha256: "a".repeat(64), token: "hf_secret"});
    expect(request.draft_id).toBeUndefined();
  });

  it("uses only the checked files for the existing model", () => {
    const checked = withCheckedFiles();
    const request = conversionRequest({...checked, form: {...checked.form, token: "hf_secret"}});
    expect(request.draft_id).toBe("d1");
    expect(request.token).toBeUndefined();
    expect(request.repository).toBeUndefined();
  });

  it("reads the repository and revision of a link and refuses other sites", () => {
    const withLink = (link: string): ConversionModel => ({...opened(), form: {...opened().form, choice: "download", link}});
    expect(repositoryRequest(withLink(" https://huggingface.co/Qwen/Qwen3-0.6B/tree/v1 "))).toMatchObject({repository: "Qwen/Qwen3-0.6B", revision: "v1"});
    expect(repositoryRequest(withLink("huggingface.co/Qwen/Qwen3-0.6B")).repository).toBe("Qwen/Qwen3-0.6B");
    expect(repositoryRequest(withLink("Qwen/Qwen3-0.6B")).revision).toBeUndefined();
    for (const refused of ["", "https://example.com/Qwen/Qwen3-0.6B", "http://huggingface.co/a/b", "https://huggingface.co.example.com/a/b", "https://user:secret@huggingface.co/a/b", "../secret", "https://huggingface.co/a/b/tree/main/sub"]) {
      expect(() => repositoryRequest(withLink(refused)), refused).toThrow();
    }
  });
});

describe("the dialog", () => {
  it("lists every kept, changed, lost and unneeded setting", () => {
    const markup = dialog(withCheckedFiles({report: [
      {field: "contextsize", group: "changed", old: "8192", new: "max_model_len 8192"},
      {field: "threads", group: "lost", old: "8", note: "vLLM chooses it."},
      {field: "temperature", group: "kept", new: "0.7"},
      {field: "port_param", group: "unneeded"}
    ]}));
    for (const heading of ["Changed (1)", "Lost (1)", "Kept (1)", "Not needed (1)"]) {
      expect(markup).toContain(heading);
    }
    for (const field of ["contextsize", "threads", "temperature", "port_param"]) {
      expect(markup).toContain(`<code>${field}</code>`);
    }
    expect(markup).toContain("8192 → max_model_len 8192");
  });

  it("marks the format of the file in the guide and keeps the list open", () => {
    const own = {id: "gguf_listed", title: "GGUF, listed model", text: "Works."};
    const model = opened({guide: {...preview().guide, your_file: own, download_hint: "Take AWQ."}});
    expect(dialog(model)).toContain("Your file: GGUF, listed model.");
    expect(dialog(model)).toContain("Take AWQ.");
    expect(dialog(model).match(/>Your file</g)).toHaveLength(1);
    expect(dialog(model)).not.toMatch(/<details id="conversionFormats" open>/);
    expect(dialog(model, ["conversionFormats"])).toMatch(/<details id="conversionFormats" open>/);
  });

  it("shows which files are still missing and which were refused", () => {
    const markup = dialog({...withCheckedFiles(), refusedFiles: ["model.safetensors is not accepted"]});
    expect(markup).toContain("missing: required, or tokenizer.model");
    expect(markup).toContain("model.safetensors is not accepted");
    expect(dialog(withCheckedFiles({files: [{name: "config.json", size: 1}, {name: "tokenizer.model", size: 1}]}))).not.toContain("missing: required");
  });

  it("says that a link to one file downloads the whole repository", () => {
    const wholeRepository = withCheckedDownload();
    const oneFile = {...wholeRepository, form: {...wholeRepository.form, link: "https://huggingface.co/Qwen/Qwen3-0.6B/blob/main/model.safetensors"}};
    expect(dialog(wholeRepository)).not.toContain("The link names one file");
    expect(dialog(oneFile)).toContain("The link names one file");
  });

  it("escapes what comes from a repository and has no inline styles", () => {
    const markup = dialog({...withCheckedFiles({warnings: ["<img src=x>"]}), originals: ["a/<b>", "c/d"]});
    expect(markup).not.toContain("<img src=x>");
    expect(markup).not.toContain("a/<b>");
    expect(markup).not.toMatch(/\sstyle=/i);
  });
});

describe("a conversion that waits for its download", () => {
  const waiting: WaitingConversion = {id: "w1", node_id: "node-a", name: "qwen-vllm", source: "qwen", repository: "Qwen/Qwen3-0.6B", commit, job_id: "j1", state: "downloading", completed_bytes: 25, total_bytes: 100};

  it("can be paused, resumed and cancelled while it is not finished", () => {
    const shown = (state: WaitingConversion["state"]): string => SafeHTML.render(waitingMarkup({...waiting, state}, true));
    expect(shown("downloading")).toContain("conversionPause");
    expect(shown("paused")).toContain("conversionResume");
    expect(shown("failed")).toContain("conversionResume");
    expect(shown("done")).not.toContain("conversionCancel");
    expect(shown("done")).toContain("data-conversion-load=\"qwen-vllm\"");
  });

  it("is listed above the models with its progress or its error", () => {
    expect(SafeHTML.render(waitingNotices([waiting]))).toContain("download 25 %");
    expect(SafeHTML.render(waitingNotices([{...waiting, state: "failed", error: "disk full"}]))).toContain("stopped: disk full");
  });
});
