import { describe, expect, it } from "vitest";
import { simpleCookFieldGroups } from "../features/cook/simple-cook/simple-cook-fields-data";
import { editVLLMSection, type VLLMSectionEdit, vllmFieldForKey, vllmFields } from "../features/cook/simple-cook/vllm-section-data";
import type { Options } from "../types";

const savedSection = {
  snapshot: {path: "/models/m", tree_digest: "a".repeat(64), repository: "org/model"},
  static_adapters: [{name: "adapter", path: "/models/a", tree_digest: "b".repeat(64)}],
  settings: {max_model_length: 8192, future_setting: {nested: [1, 2]}},
  serve_args: ["--limit-mm-per-prompt", "{\"image\": 2}"]
};

function edit(fields: Options, key: string, text: string): VLLMSectionEdit {
  const field = vllmFieldForKey(key);
  if (!field) {
    throw new Error(`The form has no field ${key}`);
  }
  return editVLLMSection(fields, field, text);
}

describe("vLLM section in Simple Cook", () => {
  it("changes one value and keeps everything the form does not show", () => {
    const fields: Options = {backend_mode: "vllm", vllm: structuredClone(savedSection)};

    expect(edit(fields, "vllm.settings.max_model_length", "4096").section).toEqual({
      ...savedSection,
      settings: {...savedSection.settings, max_model_length: 4096}
    });
    expect(fields.vllm).toEqual(savedSection);
  });

  it("builds a new section with typed values", () => {
    const fields: Options = {backend_mode: "vllm"};
    for (const [key, text] of Object.entries({
      "vllm.snapshot.path": "/models/m",
      "vllm.settings.gpu_memory_utilization": "0.4",
      "vllm.settings.enable_chunked_prefill": "false",
      "vllm.served_names": "[\"tiny\"]"
    })) {
      fields.vllm = edit(fields, key, text).section;
    }

    expect(fields.vllm).toEqual({
      snapshot: {path: "/models/m"},
      settings: {gpu_memory_utilization: 0.4, enable_chunked_prefill: false},
      served_names: ["tiny"]
    });
  });

  it("leaves a cleared value out instead of writing an empty one", () => {
    expect(edit({vllm: structuredClone(savedSection)}, "vllm.settings.max_model_length", " ").section).toEqual({
      ...savedSection,
      settings: {future_setting: {nested: [1, 2]}}
    });
  });

  it("warns before it replaces text that is not a number", () => {
    expect(edit({}, "vllm.settings.max_model_length", "long").parsed?.warnings).toHaveLength(1);
  });

  it("offers the form for vLLM only, and still shows a leftover section on other backends", () => {
    const groupsFor = (mode: string) => simpleCookFieldGroups({vllm: structuredClone(savedSection)}, () => undefined, mode)
      .map(group => [group.section, group.keys] as const);

    expect(groupsFor("vllm")[0]).toEqual(["vllm", [...vllmFields.map(field => field.key), "vllm"]]);
    expect(groupsFor("kobold")).toContainEqual(["other", ["vllm"]]);
  });
});
