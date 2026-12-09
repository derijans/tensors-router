import { beforeEach, describe, expect, it } from "vitest";
import { state } from "../state/app-state";
import { defaultConfigForNode, groupedFieldKeys } from "../features/cook/simple-cook/simple-cook-data";
import { optionDefinition, testInventory, testModel, testNode } from "./factories";
import { fieldRenderContext } from "../features/cook/simple-cook/simple-cook-selection";
import { importedConfigNameStem, parseImportedOptions } from "../features/cook/simple-cook/simple-cook-import-data";
import { comparisonClass, fieldChoices, strictChoices } from "../features/cook/simple-cook/simple-cook-field-values-data";

describe("simple cook option data", () => {
  beforeEach(() => {
    state.simpleCook.nodeID = "node-a";
    state.simpleCook.configID = "active";
    state.simpleCook.fields = {};
    state.inventory = testInventory([], [], []);
  });

  it("keeps observed unknown options grouped under Other", () => {
    const known = optionDefinition("model_param", "string", "llm");
    const observed = optionDefinition("surprise_backend_key", "json", "other", false);
    const groups = groupedFieldKeys(
      {model_param: "model.gguf", surprise_backend_key: "custom"},
      key => key === "model_param" ? known : observed
    );
    expect(groups.find(group => group.section === "llm")?.keys).toContain("model_param");
    expect(groups.find(group => group.section === "other")?.keys).toContain("surprise_backend_key");
  });

  it("keeps custom observed values alongside catalog choices", () => {
    const definition = {
      ...optionDefinition("sampling_method", "string", "image"),
      choices: ["euler", "heun"]
    };
    state.inventory = testInventory([definition], [], [
      testModel("active", {sampling_method: "custom_sampler"})
    ]);
    const choices = fieldChoices("sampling_method", definition, fieldRenderContext());
    expect(choices).toEqual(["euler", "heun", "custom_sampler"]);
  });

  it("offers only the choices the effective backend accepts", () => {
    const definition = {
      ...optionDefinition("decision_type", "string", "llm"),
      choices: ["auto", "none", "clef", "d3"],
      choices_by_backend: {kobold: ["auto", "none", "clef"], llama_sdcpp: ["auto", "none", "clef"], vllm: ["auto", "none", "d3"]}
    };
    state.inventory = testInventory([definition], [], [
      testModel("active", {}),
      testModel("vllm-config", {decision_type: "d3"}),
      testModel("custom-config", {decision_type: "custom"})
    ]);
    state.simpleCook.fields = {backend_mode: "vllm"};
    expect(fieldChoices("decision_type", definition, fieldRenderContext())).toEqual(["auto", "none", "d3"]);
    state.simpleCook.fields = {backend_mode: "llama_sdcpp"};
    expect(fieldChoices("decision_type", definition, fieldRenderContext())).toEqual(["auto", "none", "clef"]);
    state.simpleCook.fields = {backend_mode: "kobold"};
    expect(fieldChoices("decision_type", definition, fieldRenderContext())).toEqual(["auto", "none", "clef"]);
  });

  it("keeps free choices when an option has no per-backend list", () => {
    const definition = {...optionDefinition("sampling_method", "string", "image"), choices: ["euler"]};
    expect(strictChoices(definition, "vllm")).toBeUndefined();
    expect(strictChoices({...definition, choices_by_backend: {vllm: ["d3"]}}, "kobold")).toBeUndefined();
  });

  it("does not color empty comparable values as real differences", () => {
    state.simpleCook.fields = {sampling_method: ""};
    state.inventory = testInventory([], [], [
      testModel("active", {sampling_method: ""}),
      testModel("empty-null", {sampling_method: null}),
      testModel("empty-array", {sampling_method: []}),
      testModel("empty-object", {sampling_method: {}})
    ]);
    expect(comparisonClass("sampling_method", "image", fieldRenderContext())).toBe("compare-none");
  });

  it("offers music capability files for music option fields", () => {
    const definition = {
      ...optionDefinition("musicvae", "string", "music"),
      model_role: "music"
    };
    state.inventory = testInventory([definition], [], [
      {
        ...testModel("active"),
        capabilities: {
          music: {
            vae: "music-vae.gguf"
          }
        }
      }
    ]);
    expect(fieldChoices("musicvae", definition, fieldRenderContext())).toContain("music-vae.gguf");
  });

  it("defaults gpulayers to a number for a GPU node", () => {
    const node = testNode();
    node.hardware = {max_threads: 8, gpu_backend: "cuda", gpu_count: 1};
    const defaults = defaultConfigForNode(node);
    expect(typeof defaults.gpulayers).toBe("number");
    expect(defaults.gpulayers).toBe(-1);
  });

  it("defaults gpulayers to zero for a CPU node", () => {
    const node = testNode();
    node.hardware = {max_threads: 8, gpu_backend: "cpu", gpu_count: 0};
    const defaults = defaultConfigForNode(node);
    expect(typeof defaults.gpulayers).toBe("number");
    expect(defaults.gpulayers).toBe(0);
  });
});

describe("imported KCPPS parsing", () => {
  it("accepts a JSON object as options", () => {
    expect(parseImportedOptions(`{"model_param":"model.gguf","gpulayers":99}`)).toEqual({
      model_param: "model.gguf",
      gpulayers: 99
    });
  });

  it("rejects malformed JSON", () => {
    expect(() => parseImportedOptions("{not json")).toThrow("not valid JSON");
  });

  it("rejects a JSON array", () => {
    expect(() => parseImportedOptions("[1,2,3]")).toThrow("expected a JSON object");
  });

  it("rejects a bare JSON scalar", () => {
    expect(() => parseImportedOptions("42")).toThrow("expected a JSON object");
  });

  it("derives a safe id stem from the filename, stripping the kcpps/json extension", () => {
    expect(importedConfigNameStem("My Model.kcpps")).toBe("My-Model");
    expect(importedConfigNameStem("config.json")).toBe("config");
    expect(importedConfigNameStem(".kcpps")).toBe("imported-config");
  });
});
