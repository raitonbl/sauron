import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { arr } from "../api/decode";
import { decodePreset } from "../api/decoders";
import type { ProjectParameter } from "../api/types";
import { filterPresets, presetFile, presetNameError, valueSourceText } from "./preset";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");
const presets = arr(decodePreset)(await Bun.file(join(GOLDEN, "project-preset-list.json")).json());
const production = presets[0] as (typeof presets)[number];

describe("TestPresetNameError", () => {
  test.each<[string, string, string | undefined]>([
    ["blank: not judged", "", undefined],
    ["lower-case letters, digits, dashes and underscores", "staging-eu_2", undefined],
    [
      "capitals and a space: the rule, and a name that follows it",
      "Staging EU",
      "A name uses lower-case letters, digits, dashes and underscores. Try staging-eu.",
    ],
    [
      "a leading dash: the name without it",
      "-eu",
      "A name uses lower-case letters, digits, dashes and underscores. Try eu.",
    ],
    [
      "nothing to keep: the rule alone",
      "!!",
      "A name uses lower-case letters, digits, dashes and underscores.",
    ],
    [
      "another preset's name",
      "staging",
      "The project already has a preset named staging. Give this one another name.",
    ],
  ])("%s", (_, name, want) => {
    // Arrange
    // Act
    const got = presetNameError(name, ["staging"]);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestPresetFile", () => {
  test.each<[string, string, boolean, string]>([
    ["a new preset: YAML", "canary", false, "canary.preset.yaml"],
    ["no name yet", "", false, "<name>.preset.yaml"],
    ["an unchanged name: the file as it is", "production", true, "production.preset.json"],
    ["a rename keeps the format", "prod", true, "prod.preset.json"],
  ])("%s", (_, name, edited, want) => {
    // Arrange
    // Act
    const got = presetFile(name, edited ? production : undefined);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestFilterPresets", () => {
  test.each<[string, string, string[]]>([
    ["no text: all", " ", ["production", "staging"]],
    ["by name, case ignored", "STAG", ["staging"]],
    ["by a parameter it sets", "repository", ["staging"]],
    ["no match", "canary", []],
  ])("%s", (_, query, want) => {
    // Arrange
    // Act
    const got = filterPresets(presets, query);

    // Assert
    expect(got.map((p) => p.name)).toEqual(want);
  });
});

describe("TestValueSourceText", () => {
  test.each<[string, ProjectParameter["valueSource"], string | undefined]>([
    ["the values file", "values", "from values.yaml"],
    ["the web app", "web", "saved in the web app"],
    ["the index's default", "default", "the default in index.yaml"],
    ["none", undefined, undefined],
  ])("%s", (_, valueSource, want) => {
    // Arrange
    const parameter: ProjectParameter = {
      name: "p",
      numberOfScenarios: 1,
      schema: { type: "string" },
      ...(valueSource === undefined ? {} : { valueSource }),
    };

    // Act
    const got = valueSourceText(parameter);

    // Assert
    expect(got).toBe(want);
  });
});
