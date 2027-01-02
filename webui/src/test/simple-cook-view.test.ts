import { describe, expect, it } from "vitest";
import { type SimpleFieldRow, fieldRowMarkup } from "../features/cook/simple-cook/simple-cook-view";
import { SafeHTML } from "../lib/safe-html";

function choiceRow(value: string): SimpleFieldRow {
  return {
    key: "decision_type",
    label: "Decision Model Type",
    control: {kind: "choice", value, choices: ["auto", "none", "d3"]},
    comparisonClass: "compare-none",
    hasFieldValues: true,
    hasModelValues: false,
    virtual: false
  };
}

describe("simple cook strict choice field", () => {
  it("renders a select with the stored choice selected", () => {
    const markup = SafeHTML.render(fieldRowMarkup(choiceRow("d3")));
    expect(markup).toContain(`<select data-simple-field="decision_type">`);
    expect(markup).toContain(`<option value="d3" selected>d3</option>`);
    expect(markup).not.toContain("<datalist");
  });

  it("keeps a stored value outside the list instead of silently replacing it", () => {
    const markup = SafeHTML.render(fieldRowMarkup(choiceRow("clef")));
    expect(markup).toContain(`<option value="clef" selected>clef</option>`);
    expect(markup.indexOf(`value="clef"`)).toBeLessThan(markup.indexOf(`value="auto"`));
  });

  it("shows an unset value as not set", () => {
    expect(SafeHTML.render(fieldRowMarkup(choiceRow("")))).toContain(`<option value="" selected>not set</option>`);
  });
});
