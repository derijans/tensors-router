import type { BackendSourceKind, BackendSourceRequest } from "../../types";

export interface SourceFormValues {
  kind: string;
  repositoryURL: string;
  assetPattern: string;
  includePrereleases: boolean;
  linkURL: string;
  linkSHA256: string;
  checkIntervalHours: string;
}

export const sourceKindLabels: Record<BackendSourceKind, string> = {
  official: "Official repository",
  github: "Another GitHub repository",
  link: "Direct link to a file"
};

export function isBackendSourceKind(value: string): value is BackendSourceKind {
  return Object.hasOwn(sourceKindLabels, value);
}

export function sourceRequest(values: SourceFormValues): BackendSourceRequest {
  switch (values.kind) {
    case "github":
      return {kind: "github", repository_url: values.repositoryURL.trim(), asset_pattern: values.assetPattern.trim(), include_prereleases: values.includePrereleases};
    case "link":
      return {kind: "link", link_url: values.linkURL.trim(), link_sha256: values.linkSHA256.trim().toLowerCase()};
    default:
      return {kind: "official", check_interval_hours: Number(values.checkIntervalHours)};
  }
}
