export interface ModelLink {
  repository: string;
  revision: string;
  file: string;
}

const officialHost = "huggingface.co";
const repositoryPattern = /^[\w.-]+\/[\w.-]+$/;
const fileRoutes = ["blob", "resolve"];

export function parseModelLink(value: string): ModelLink {
  const link = value.trim();
  if (repositoryPattern.test(link)) {
    const [owner = "", name = ""] = link.split("/");
    if (safeHFSegment(owner) && safeHFSegment(name)) {
      return {repository: link, revision: "", file: ""};
    }
  }
  return parseOfficialHFURL(link.startsWith(`${officialHost}/`) ? `https://${link}` : link);
}

export function parseOfficialHFURL(value: string): ModelLink {
  if (value.startsWith("hf://")) {
    return parseHFScheme(value);
  }
  const segments = officialURLSegments(value);
  const repository = `${segments[0]}/${segments[1]}`;
  const [route, revision] = segments.slice(2);
  if (route === undefined) {
    return {repository, revision: "", file: ""};
  }
  if (route === "tree" && revision !== undefined && segments.length === 4) {
    return {repository, revision, file: ""};
  }
  if (!fileRoutes.includes(route) || revision === undefined || segments.length < 5) {
    throw new Error("URL must identify a model repository or model file");
  }
  return {repository, revision, file: segments.slice(4).join("/")};
}

function parseHFScheme(value: string): ModelLink {
  const match = /^hf:\/\/([\w.-]+\/[\w.-]+)(?:@([\w.-]+)\/(.+))?$/.exec(value);
  if (!match || match[3]?.split("/").some(segment => !safeHFSegment(segment))) {
    throw new Error("Invalid hf:// model URL");
  }
  return {repository: match[1]!, revision: match[2] || "", file: match[3] || ""};
}

function officialURLSegments(value: string): string[] {
  let parsed: URL;
  try {
    parsed = new URL(value);
  } catch {
    throw new Error("Enter an official Hugging Face model URL");
  }
  if (parsed.protocol !== "https:" || parsed.hostname !== officialHost || parsed.port || parsed.username || parsed.password) {
    throw new Error("Only https://huggingface.co model URLs are accepted");
  }
  let segments: string[];
  try {
    segments = parsed.pathname.split("/").filter(Boolean).map(segment => decodeURIComponent(segment));
  } catch {
    throw new Error("Invalid Hugging Face model URL encoding");
  }
  if (segments.length < 2 || !segments.every(safeHFSegment)) {
    throw new Error("Invalid Hugging Face model URL");
  }
  return segments;
}

function safeHFSegment(value: string): boolean {
  return value.length > 0 && value.length <= 255 && value !== "." && value !== ".." && /^[\w.+-]+$/u.test(value);
}
