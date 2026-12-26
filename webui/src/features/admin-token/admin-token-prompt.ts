import { adminTokenRequired } from "../../api/admin-token";
import { errorType } from "../../api/client";
import { adminTokenElements } from "./admin-token-elements";
import { createAdminTokenKeeper } from "./admin-token-keeper";

const {dialog, form, input, reason: reasonText, cancelButton} = adminTokenElements;

let answer: ((token: string) => void) | null = null;

export const adminTokenKeeper = createAdminTokenKeeper({
  askForToken,
  isRefusal: error => errorType(error) === adminTokenRequired
});

export function bindAdminTokenPrompt(): void {
  form.addEventListener("submit", event => {
    event.preventDefault();
    finish(input.value.trim());
  });
  cancelButton.addEventListener("click", () => finish(""));
  dialog.addEventListener("cancel", event => {
    event.preventDefault();
    finish("");
  });
}

function askForToken(reason: string): Promise<string> {
  finish("");
  reasonText.textContent = reason;
  dialog.showModal();
  input.focus();
  return new Promise(resolve => {
    answer = resolve;
  });
}

function finish(token: string): void {
  const resolve = answer;
  answer = null;
  input.value = "";
  if (dialog.open) {
    dialog.close();
  }
  resolve?.(token);
}
