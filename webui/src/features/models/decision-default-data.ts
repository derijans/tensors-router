import type { Model } from "../../types";

export type DecisionDefaultStatus = "default" | "ignored";

const utf8 = new TextEncoder();

export function decisionDefaultStatus(models: readonly Model[]): Map<string, DecisionDefaultStatus> {
  const markedPublicIDs = [...new Set(models.filter(countsAsMarkedDecisionModel).map(model => model.public_id))].sort(compareUtf8);
  return new Map(markedPublicIDs.map((publicID, index) => [publicID, index === 0 ? "default" : "ignored"]));
}

function compareUtf8(left: string, right: string): number {
  const leftBytes = utf8.encode(left);
  const rightBytes = utf8.encode(right);
  const sharedLength = Math.min(leftBytes.length, rightBytes.length);
  for (let index = 0; index < sharedLength; index++) {
    const difference = (leftBytes[index] ?? 0) - (rightBytes[index] ?? 0);
    if (difference !== 0) {
      return difference;
    }
  }
  return leftBytes.length - rightBytes.length;
}

function countsAsMarkedDecisionModel(model: Model): boolean {
  return model.decision_default === true && !model.disabled && model.available && model.capabilities.decisions !== undefined;
}
