import { describe, expect, it } from "vitest";
import { decisionDefaultStatus } from "../features/models/decision-default-data";
import type { Model } from "../types";
import { testModel } from "./factories";

function decisionModel(id: string, overrides: Partial<Model> = {}): Model {
  return {...testModel(id), backend_mode: "llama_sdcpp", capabilities: {decisions: {type: "clef"}}, ...overrides};
}

function marked(id: string, overrides: Partial<Model> = {}): Model {
  return decisionModel(id, {decision_default: true, ...overrides});
}

describe("decisionDefaultStatus", () => {
  it("marks the only marked decision model as the default", () => {
    const statuses = decisionDefaultStatus([decisionModel("d1-a"), marked("d1-b")]);
    expect([...statuses]).toEqual([["d1-b", "default"]]);
  });

  it("keeps the first marked public ID by byte order and flags the others as ignored", () => {
    const statuses = decisionDefaultStatus([marked("zeta"), marked("alpha")]);
    expect(statuses.get("alpha")).toBe("default");
    expect(statuses.get("zeta")).toBe("ignored");
  });

  it("orders public IDs case-sensitively like Go sort.Strings", () => {
    const statuses = decisionDefaultStatus([marked("d1-a"), marked("D1-b")]);
    expect(statuses.get("D1-b")).toBe("default");
    expect(statuses.get("d1-a")).toBe("ignored");
  });

  it("orders public IDs by UTF-8 bytes rather than UTF-16 code units", () => {
    const statuses = decisionDefaultStatus([marked("d-\u{1F600}"), marked("d-～")]);
    expect(statuses.get("d-～")).toBe("default");
    expect(statuses.get("d-\u{1F600}")).toBe("ignored");
  });

  it("ignores marked models that are disabled, unavailable or not decision models", () => {
    const statuses = decisionDefaultStatus([
      marked("a-disabled", {disabled: true}),
      marked("b-unavailable", {available: false}),
      {...testModel("c-text"), decision_default: true},
      marked("d-ready")
    ]);
    expect([...statuses]).toEqual([["d-ready", "default"]]);
  });

  it("folds replicas that share a public ID into one entry", () => {
    const statuses = decisionDefaultStatus([marked("d1-a"), marked("d1-a", {node_id: "node-b"})]);
    expect([...statuses]).toEqual([["d1-a", "default"]]);
  });
});
