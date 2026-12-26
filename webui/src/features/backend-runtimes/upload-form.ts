import { loadBackendRuntimes } from "./backend-runtimes";
import { openBackendDialog } from "./backend-runtimes-dialog";
import { shownBackend } from "./backend-runtimes-state";
import { startUpload } from "./backend-uploads";
import { formText } from "./form-values";
import { uploadFormMarkup } from "./upload-form-view";

export function openUploadDialog(backendID: string): void {
  const target = shownBackend(backendID);
  openBackendDialog({
    content: uploadFormMarkup(target.backend.display_name, target.nodeName),
    submitLabel: "Preparing the upload…",
    submit: async form => {
      const values = new FormData(form);
      const file = values.get("file");
      if (!(file instanceof File) || file.size === 0) {
        throw new Error("The chosen file is empty.");
      }
      await startUpload(target, {file, label: formText(values, "label").trim(), sha256: formText(values, "sha256").trim()}, loadBackendRuntimes);
    }
  });
}
