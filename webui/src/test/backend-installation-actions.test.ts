import { describe, expect, it } from "vitest";
import { installationActions, installationRows, shortenedHistory } from "../features/backend-runtimes/installation-history-data";
import type { BackendFileState } from "../types";
import { backend, installation, management, operation } from "./backend-runtimes-fixtures";

const fileStates: BackendFileState[] = ["ready", "changed", "missing", "deleting", "files_deleted"];
const both = [true, false];

const combinations = both.flatMap(enabled => both.flatMap(locked => fileStates.flatMap(fileState => both.flatMap(active => both.flatMap(running => both.flatMap(managed => both.flatMap(operating => both.map(uploading => ({enabled, locked, fileState, active, running, managed, operating, uploading}))))))))
);

type Combination = typeof combinations[number];

function actionsFor(combination: Combination): ReturnType<typeof installationActions> {
  const subject = installation({file_state: combination.fileState, managed: combination.managed});
  return installationActions(
    management({enabled: combination.enabled, locked: combination.locked}),
    backend({
      installations: [subject],
      active_installation_id: combination.active ? subject.id : "0000000b",
      running: combination.running ? [{installation_id: subject.id, binary_path: "/b", selected: combination.active}] : [],
      ...(combination.operating ? {operation: operation()} : {})
    }),
    subject,
    combination.uploading
  );
}

function violations(broken: (combination: Combination, actions: ReturnType<typeof installationActions>) => boolean): Combination[] {
  return combinations.filter(combination => broken(combination, actionsFor(combination)));
}

describe("actions for an installation", () => {
  it("offers nothing while management is off or locked", () => {
    expect(violations((combination, actions) => (!combination.enabled || combination.locked) && (actions.use !== "none" || actions.deleteFiles !== "none"))).toEqual([]);
  });

  it("never offers to delete files that are in use, running, gone or not from the router", () => {
    expect(violations((combination, actions) => (combination.active || combination.running || !combination.managed || combination.fileState === "files_deleted") && actions.deleteFiles !== "none")).toEqual([]);
  });

  it("never offers to use deleted files or the version that is in use", () => {
    expect(violations((combination, actions) => (combination.active || combination.fileState === "deleting" || combination.fileState === "files_deleted") && actions.use !== "none")).toEqual([]);
  });

  it("starts nothing while another action or an upload runs", () => {
    expect(violations((combination, actions) => (combination.operating || combination.uploading) && (actions.use === "available" || actions.deleteFiles === "available"))).toEqual([]);
  });

  it("offers both actions for every other managed version, also to finish a deletion", () => {
    const idle = {enabled: true, locked: false, active: false, running: false, managed: true, operating: false, uploading: false};
    expect(fileStates.map(fileState => ({fileState, ...actionsFor({...idle, fileState})}))).toEqual([
      {fileState: "ready", use: "available", deleteFiles: "available"},
      {fileState: "changed", use: "available", deleteFiles: "available"},
      {fileState: "missing", use: "available", deleteFiles: "available"},
      {fileState: "deleting", use: "none", deleteFiles: "available"},
      {fileState: "files_deleted", use: "none", deleteFiles: "none"}
    ]);
  });

  it("offers the active version again when the router refuses to start it", () => {
    const subject = installation({file_state: "changed"});
    const refused = backend({installations: [subject], active_installation_id: subject.id, unavailable: "its files changed"});
    expect(installationActions(management(), refused, subject, false)).toEqual({use: "available", deleteFiles: "none"});
  });
});

describe("history rows", () => {
  const installations = Array.from({length: 8}, (_, index) => installation({id: `0000000${index}`, version: `b${index}`}));

  it("keeps the version in use visible in the short history", () => {
    const rows = installationRows(management(), backend({installations, active_installation_id: "00000007"}), false);
    expect(shortenedHistory(rows).map(row => row.installation.version)).toEqual(["b0", "b1", "b2", "b3", "b4", "b7"]);
  });

  it("names what stands out about the files, and nothing for a version that is simply on disk", () => {
    const states = [
      installation({id: "00000001"}),
      installation({id: "00000002"}),
      installation({id: "00000003"}),
      installation({id: "00000004", file_state: "missing"})
    ];
    const rows = installationRows(management(), backend({
      installations: states,
      active_installation_id: "00000001",
      running: [{installation_id: "00000002", binary_path: "/b", selected: false}]
    }), false);
    expect(rows.map(row => row.state?.label ?? null)).toEqual(["In use", "Still running", null, "Files missing"]);
  });

  it("does not call a stored version in use while config.yaml applies", () => {
    const rows = installationRows(management({enabled: false, reason: "switched_off"}), backend({installations, active_installation_id: "00000001"}), false);
    expect(rows.some(row => row.active || row.state?.label === "In use")).toBe(false);
  });
});
