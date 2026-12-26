import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { adminTokenRequired } from "../api/admin-token";
import { changeBackendManagement, getBackendRuntimes, requireUploadAdmission, uploadBackend } from "../api/backend-runtimes-api";
import { errorType, setCsrfToken } from "../api/client";
import { UploadAbortedError } from "../api/upload-client";

interface Answer {
  status: number;
  body: unknown;
}

let answer: Answer | "network failure" | "no answer";
let uploads: FakeUpload[];

class FakeUpload extends EventTarget {
  upload = new EventTarget();
  headers: Record<string, string> = {};
  method = "";
  path = "";
  status = 0;
  statusText = "";
  responseText = "";

  constructor() {
    super();
    uploads.push(this);
  }

  open(method: string, path: string): void {
    this.method = method;
    this.path = path;
  }

  setRequestHeader(name: string, value: string): void {
    this.headers[name] = value;
  }

  send(): void {
    if (answer === "no answer") {
      return;
    }
    if (answer !== "network failure") {
      this.status = answer.status;
      this.responseText = JSON.stringify(answer.body);
    }
    this.dispatchEvent(new Event(answer === "network failure" ? "error" : "load"));
  }

  abort(): void {
    this.dispatchEvent(new Event("abort"));
  }
}

const target = {nodeID: "worker 1", adminToken: "typed-token"};

function upload(signal = new AbortController().signal) {
  return uploadBackend(target, "llama-server", {file: new File(["x"], "my build&1.zip"), label: "mine", sha256: "", signal, onProgress: () => undefined});
}

function refusal(type: string): Answer {
  return {status: 403, body: {error: {type, message: "refused"}}};
}

beforeEach(() => {
  uploads = [];
  answer = {status: 202, body: {sha256: "abc"}};
  vi.stubGlobal("XMLHttpRequest", FakeUpload);
  setCsrfToken("csrf-value");
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  setCsrfToken("");
});

describe("backend runtimes requests", () => {
  it("sends the typed token as a header and never in the address", async () => {
    const fetched = vi.fn<(path: string, options: RequestInit) => Promise<Response>>(() => Promise.resolve(new Response("{}")));
    vi.stubGlobal("fetch", fetched);
    await getBackendRuntimes(target);
    await changeBackendManagement({nodeID: "", adminToken: ""}, "enable");
    const [[viewPath, view], [changePath, change]] = fetched.mock.calls as [[string, RequestInit], [string, RequestInit]];
    expect(viewPath).toBe("/api/backend-runtimes?node_id=worker+1");
    expect(new Headers(view.headers).get("X-Router-Admin-Token")).toBe("typed-token");
    expect(changePath).toBe("/api/backend-runtimes/management");
    expect(new Headers(change.headers).has("X-Router-Admin-Token")).toBe(false);
  });

  it("uploads with the CSRF and token headers and an encoded file name", async () => {
    await expect(upload()).resolves.toEqual({sha256: "abc"});
    expect(uploads[0]).toMatchObject({
      method: "PUT",
      path: "/api/backend-runtimes/llama-server/upload?node_id=worker+1&filename=my+build%261.zip&label=mine",
      headers: {"X-CSRF-Token": "csrf-value", "X-Router-Admin-Token": "typed-token"}
    });
    expect(uploads[0]?.path).not.toContain("typed-token");
  });

  it("keeps the error type of a refused upload, so the token dialog can react", async () => {
    answer = refusal(adminTokenRequired);
    expect(errorType(await upload().catch((error: unknown) => error))).toBe(adminTokenRequired);
    answer = "network failure";
    await expect(upload()).rejects.toThrow("connection ended");
  });

  it("can be cancelled before and while it runs", async () => {
    const early = new AbortController();
    early.abort();
    await expect(upload(early.signal)).rejects.toBeInstanceOf(UploadAbortedError);
    expect(uploads).toHaveLength(0);
    answer = "no answer";
    const late = new AbortController();
    const running = upload(late.signal);
    late.abort();
    await expect(running).rejects.toBeInstanceOf(UploadAbortedError);
  });

  it("asks for admission before a file is sent, and accepts only the complaint about the missing file", async () => {
    for (const type of ["upload_size_required", "invalid_request_error"]) {
      answer = refusal(type);
      await expect(requireUploadAdmission(target, "llama-server")).resolves.toBeUndefined();
    }
    for (const type of [adminTokenRequired, "backend_management_disabled", "node_unreachable"]) {
      answer = refusal(type);
      expect(errorType(await requireUploadAdmission(target, "llama-server").catch((error: unknown) => error))).toBe(type);
    }
  });
});
