import { getRequiredElement } from "../../lib/dom";

export const backendRuntimesElements = {
  updateFlag: getRequiredElement("backendsFlag", HTMLElement),
  nodePicker: getRequiredElement("backendNodePicker", HTMLElement),
  nodeSelect: getRequiredElement("backendNodeSelect", HTMLSelectElement),
  status: getRequiredElement("backendRuntimesStatus", HTMLElement),
  management: getRequiredElement("backendManagement", HTMLElement),
  cards: getRequiredElement("backendRuntimesCards", HTMLElement),
  dialog: getRequiredElement("backendRuntimesDialog", HTMLDialogElement),
  dialogBody: getRequiredElement("backendRuntimesDialogBody", HTMLElement),
  dialogStatus: getRequiredElement("backendRuntimesDialogStatus", HTMLElement)
};
