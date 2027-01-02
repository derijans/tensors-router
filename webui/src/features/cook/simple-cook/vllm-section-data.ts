import { cloneOptions, parseOptionInput } from "../../../domain/option-values";
import { isJsonObject, type JsonObject } from "../../../lib/json";
import type { JsonValue, Options, ParseResult } from "../../../types";

export const vllmSectionKey = "vllm";

export interface VLLMField {
  key: string;
  path: readonly string[];
  label: string;
  valueType: "string" | "number" | "bool" | "json";
  choices?: readonly string[];
  suggestions?: readonly string[];
  placeholder?: string;
}

const listPlaceholder = '["value"]';

const tasks = [
  "generate", "multimodal", "embed", "classify", "score", "rerank", "reward", "pooling",
  "token_embed", "token_classify", "transcription", "translation", "realtime"
];

export const vllmFields: readonly VLLMField[] = [
  vllmField("snapshot.path", "Model folder", "string", {placeholder: "required"}),
  vllmField("snapshot.tree_digest", "Model folder SHA-256", "string", {placeholder: "required"}),
  vllmField("snapshot.repository", "Repository", "string"),
  vllmField("snapshot.revision", "Revision", "string"),
  vllmField("gguf.path", "GGUF File (NVIDIA only, experimental)", "string"),
  vllmField("gguf.sha256", "GGUF SHA-256", "string"),
  vllmField("allow_incompatible_model", "Try Incompatible GGUF", "bool"),
  vllmField("runner", "Runner", "string", {choices: ["generate", "pooling", "transcription"]}),
  vllmField("task", "Task", "string", {suggestions: tasks}),
  vllmField("served_names", "Served Names", "json", {placeholder: listPlaceholder}),
  vllmField("settings.dtype", "Data Type", "string", {suggestions: ["auto", "bfloat16", "float16", "float32"]}),
  vllmField("settings.max_model_length", "Context Length", "number"),
  vllmField("settings.gpu_memory_utilization", "Memory Share (0 to 1)", "number"),
  vllmField("settings.max_number_sequences", "Max Sequences", "number"),
  vllmField("settings.max_num_active_seqs", "Max Active Sequences", "number"),
  vllmField("settings.tensor_parallel_size", "Tensor Parallel Size", "number"),
  vllmField("settings.pipeline_parallel_size", "Pipeline Parallel Size", "number"),
  vllmField("settings.data_parallel_size", "Data Parallel Size", "number"),
  vllmField("settings.enable_chunked_prefill", "Chunked Prefill", "bool"),
  vllmField("settings.enable_extensible_kv_cache", "Extensible KV Cache", "bool"),
  vllmField("serve_args", "Serve Arguments", "json", {placeholder: listPlaceholder}),
  vllmField("trust_remote_code", "Trust Remote Code", "bool"),
  vllmField("trust_request_mm_kwargs", "Trust Request Processor Arguments", "bool"),
  vllmField("external_tool_servers", "External Tool Servers", "json", {placeholder: '["host:port"]'})
];

export function vllmFieldForKey(key: string): VLLMField | undefined {
  return vllmFields.find(field => field.key === key);
}

export function vllmFieldValue(fields: Options, field: VLLMField): JsonValue | undefined {
  let value: JsonValue | undefined = fields[vllmSectionKey];
  for (const name of field.path) {
    value = isJsonObject(value) ? value[name] : undefined;
  }
  return value;
}

export interface VLLMSectionEdit {
  section: JsonObject;
  parsed: ParseResult | null;
}

export function editVLLMSection(fields: Options, field: VLLMField, text: string): VLLMSectionEdit {
  if (!text.trim()) {
    return {section: withoutVLLMField(fields, field), parsed: null};
  }
  const parsed = parseOptionInput({key: field.key, name: field.label, lane: "runtime", value_type: field.valueType, known: true}, text);
  return {section: withVLLMFieldValue(fields, field, parsed.value), parsed};
}

function withVLLMFieldValue(fields: Options, field: VLLMField, value: JsonValue): JsonObject {
  const section = clonedSection(fields);
  const {parentPath, name} = splitPath(field);
  let parent = section;
  for (const parentName of parentPath) {
    const existing = parent[parentName];
    const child = isJsonObject(existing) ? existing : {};
    parent[parentName] = child;
    parent = child;
  }
  parent[name] = value;
  return section;
}

export function withoutVLLMField(fields: Options, field: VLLMField): JsonObject {
  const section = clonedSection(fields);
  const {parentPath, name} = splitPath(field);
  let parent: JsonValue | undefined = section;
  for (const parentName of parentPath) {
    parent = isJsonObject(parent) ? parent[parentName] : undefined;
  }
  if (isJsonObject(parent)) {
    delete parent[name];
  }
  return section;
}

function vllmField(dottedPath: string, label: string, valueType: VLLMField["valueType"], hints: Pick<VLLMField, "choices" | "suggestions" | "placeholder"> = {}): VLLMField {
  return {
    key: `${vllmSectionKey}.${dottedPath}`,
    path: dottedPath.split("."),
    label,
    valueType,
    ...(valueType === "bool" ? {choices: ["true", "false"]} : {}),
    ...hints
  };
}

function splitPath(field: VLLMField): {parentPath: readonly string[]; name: string} {
  return {parentPath: field.path.slice(0, -1), name: field.path.at(-1) ?? ""};
}

function clonedSection(fields: Options): JsonObject {
  const section = cloneOptions(fields)[vllmSectionKey];
  return isJsonObject(section) ? section : {};
}
