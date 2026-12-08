import { describe, expect, it } from "vitest";
import { advancedCookRequest } from "../features/cook/constructor/constructor-request-data";
import { rawFileKeysForLane, validAssignmentKey } from "../features/cook/constructor/constructor-field-data";
import { usedPaths } from "../features/cook/constructor/constructor-selection-data";
import type { ConstructorDraft, Options, PaletteComponentPayload } from "../types";
import { testInventory, testModel } from "./factories";

describe("KoboldCpp transcription model keys", () => {
  it("offers transcribemodel and transcribealigner as raw voice file keys", () => {
    expect(rawFileKeysForLane("voice")).toContain("transcribemodel");
    expect(rawFileKeysForLane("voice")).toContain("transcribealigner");
    expect(validAssignmentKey("voice", "transcribealigner")).toBe(true);
  });

  it("moves a transcribemodel-only voice config to another node as its transcription file", () => {
    const request = advancedCookRequest(voiceContext({transcribemodel: "C:/models/qwen3-asr.gguf"}), {id: "asr", overwrite: false});
    expect(request.components).toEqual([{
      kind: "voice",
      node_id: "node-b",
      node_url: "",
      source: "file",
      file_path: "C:/models/qwen3-asr.gguf",
      option_key: "transcribemodel"
    }]);
  });

  it("lists transcription files among the used paths", () => {
    const paths = usedPaths(voicePayload({transcribemodel: "asr.gguf", transcribealigner: "aligner.gguf"}));
    expect(paths).toContain("transcribemodel: asr.gguf");
    expect(paths).toContain("transcribealigner: aligner.gguf");
  });
});

function voiceContext(options: Options) {
  const payload = voicePayload(options);
  const draft: ConstructorDraft = {
    lanes: {text: null, image: null, embeddings: null, voice: payload, music: null},
    targetNodes: {text: "", image: "", embeddings: "", voice: "node-b", music: ""},
    laneOptions: {text: {}, image: {}, embeddings: {}, voice: {}, music: {}},
    backendMode: "kobold",
    backendTouched: false,
    options: {},
    fieldEditor: null,
    fieldPresets: [],
    showUsedAll: false,
    showOptionsAll: false,
    cleanSnapshot: ""
  };
  return {draft, inventory: testInventory([], [])};
}

function voicePayload(options: Options): PaletteComponentPayload {
  return {
    type: "component",
    lane: "voice",
    label: "asr",
    subtitle: "asr.kcpps",
    meta: [],
    model: testModel("asr", options),
    component: {kind: "voice", node_id: "node-a", source: "config", model_id: "asr"}
  };
}
