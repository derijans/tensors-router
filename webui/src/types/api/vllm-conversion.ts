export interface ConversionLine {
  field: string;
  group: "kept" | "changed" | "lost" | "unneeded";
  old?: string;
  new?: string;
  note?: string;
  needs_confirmation?: boolean;
}

export interface ConversionProblem {
  code: string;
  kind?: string;
  message: string;
}

export interface FormatAdvice {
  id: string;
  title: string;
  text: string;
}

export interface FormatGuide {
  your_file?: FormatAdvice;
  download_hint?: string;
  formats: FormatAdvice[];
  rule_of_thumb: string;
}

export interface ConversionDownload {
  repository: string;
  commit: string;
  format: string;
  total_bytes: number;
  weight_bytes: number;
  duplicate_bytes?: number;
  free_bytes: number;
  marked_unsafe?: boolean;
}

export interface ConversionFile {
  name: string;
  size: number;
}

export interface ConversionPreview {
  node_id: string;
  config: string;
  config_sha256: string;
  backend_mode: string;
  name: string;
  model: {path: string; size_bytes?: number; architecture?: string; usable: boolean; problems: ConversionProblem[]};
  files: ConversionFile[];
  download?: ConversionDownload;
  downloader: {available: boolean; reason?: string; token_configured: boolean};
  originals: string[];
  report: ConversionLine[];
  incompatible: ConversionProblem[];
  blockers: ConversionProblem[];
  warnings: string[];
  guide: FormatGuide;
  memory_share?: number;
}

export interface ConversionRequest {
  node_id: string;
  config?: string;
  config_sha256?: string;
  draft_id?: string;
  repository?: string;
  revision?: string;
  token?: string;
  name?: string;
  confirmed_losses?: string[];
  allow_incompatible?: boolean;
  confirm_unsafe?: boolean;
  memory_share?: number;
  search_by_file_name?: boolean;
}

export interface ConversionDraft {
  id: string;
  files: ConversionFile[];
}

export interface WaitingConversion {
  id: string;
  node_id: string;
  name: string;
  source: string;
  repository: string;
  commit: string;
  job_id?: string;
  state: "starting" | "downloading" | "paused" | "failed" | "done";
  completed_bytes: number;
  total_bytes: number;
  error?: string;
}

export interface ConversionResult {
  node_id: string;
  name: string;
  written: boolean;
  waiting?: WaitingConversion;
}
