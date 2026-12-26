import { getRequiredElement } from "../../lib/dom";

export const adminTokenElements = {
  dialog: getRequiredElement("adminTokenDialog", HTMLDialogElement),
  form: getRequiredElement("adminTokenForm", HTMLFormElement),
  input: getRequiredElement("adminTokenInput", HTMLInputElement),
  reason: getRequiredElement("adminTokenReason", HTMLElement),
  cancelButton: getRequiredElement("adminTokenCancelButton", HTMLButtonElement)
};
