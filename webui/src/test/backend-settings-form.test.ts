import { describe, expect, it } from "vitest";
import { changedSettings, settingEditor, settingNamedIn, settingText, unchangedRestartValue } from "../features/backend-runtimes/settings-form-data";
import { setting } from "./backend-runtimes-fixtures";

const settings = [
  setting({value: `["--threads","4"]`, file_value: `["--threads","8"]`}),
  setting({key: "llama.data_dir", kind: "string", applies: "router_restart", value: "/data"}),
  setting({key: "llama.hide_window", kind: "boolean", value: "true"})
];

const untouched = settings.map(entry => ({key: entry.key, text: settingText(entry)}));

function typed(key: string, text: string) {
  return untouched.map(input => input.key === key ? {key, text} : input);
}

describe("backend settings form", () => {
  it("sends nothing when nothing was changed, also with Windows line breaks", () => {
    expect(changedSettings(settings, untouched)).toEqual({});
    expect(changedSettings(settings, typed("llama.extra_args", "--threads\r\n4"))).toEqual({});
  });

  it("sends only the changed value, with one argument per line and spaces inside kept", () => {
    expect(changedSettings(settings, typed("llama.extra_args", "--threads\n4\n\n--alias\nmy model\n"))).toEqual({"llama.extra_args": `["--threads","4","--alias","my model"]`});
    expect(changedSettings(settings, typed("llama.hide_window", "false"))).toEqual({"llama.hide_window": "false"});
    expect(changedSettings(settings, typed("llama.extra_args", ""))).toEqual({"llama.extra_args": "[]"});
  });

  it("edits a list as JSON when an argument does not fit on one line, so it is not split", () => {
    const multiline = setting({value: `["--grammar","a\\nb"]`});
    expect(settingEditor(multiline)).toBe("json");
    expect(changedSettings([multiline], [{key: multiline.key, text: settingText(multiline)}])).toEqual({});
  });

  it("finds the field an error belongs to by its whole name", () => {
    const keys = ["kobold.multiuser", "llama.extra_args", "llama.extra"];
    expect(settingNamedIn("llama.extra_args must not contain --host", keys)).toBe("llama.extra_args");
    expect(settingNamedIn("check the value of kobold.multiuser.", keys)).toBe("kobold.multiuser");
    expect(settingNamedIn("another operation is running", keys)).toBe("");
  });

  it("restarts without a change through a stored value of this backend", () => {
    expect(unchangedRestartValue(settings, "llama-server")).toEqual({"llama.extra_args": `["--threads","4"]`});
    expect(unchangedRestartValue(settings, "koboldcpp")).toEqual({});
  });
});
