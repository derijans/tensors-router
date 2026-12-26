import { saveBackendSource } from "../../api/backend-runtimes-api";
import { loadBackendRuntimes } from "./backend-runtimes";
import { openBackendDialog, renderBackendDialog } from "./backend-runtimes-dialog";
import { asAdmin, shownBackend } from "./backend-runtimes-state";
import { formChecked, formText } from "./form-values";
import { type SourceFormValues, sourceRequest } from "./source-form-data";
import { sourceFormMarkup, sourceFormValues } from "./source-form-view";

export function openSourceDialog(backendID: string): void {
  const {nodeID, backend} = shownBackend(backendID);
  let values = sourceFormValues(backend);
  openBackendDialog({
    content: sourceFormMarkup(backend, values),
    changed: form => {
      const typed = typedValues(values, form);
      const kindChanged = typed.kind !== values.kind;
      values = typed;
      if (kindChanged) {
        renderBackendDialog(sourceFormMarkup(backend, values));
      }
    },
    submit: async form => {
      await asAdmin(nodeID, target => saveBackendSource(target, backendID, sourceRequest(typedValues(values, form))));
      await loadBackendRuntimes();
    }
  });
}

function typedValues(previous: SourceFormValues, form: HTMLFormElement): SourceFormValues {
  const typed = new FormData(form);
  const text = (field: keyof SourceFormValues, fallback: string): string => typed.has(field) ? formText(typed, field) : fallback;
  const showsRepository = typed.has("repositoryURL");
  return {
    kind: text("kind", previous.kind),
    repositoryURL: text("repositoryURL", previous.repositoryURL),
    assetPattern: text("assetPattern", previous.assetPattern),
    includePrereleases: showsRepository ? formChecked(typed, "includePrereleases") : previous.includePrereleases,
    linkURL: text("linkURL", previous.linkURL),
    linkSHA256: text("linkSHA256", previous.linkSHA256),
    checkIntervalHours: text("checkIntervalHours", previous.checkIntervalHours)
  };
}
