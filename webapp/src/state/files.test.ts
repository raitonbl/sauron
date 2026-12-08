import { describe, expect, test } from "bun:test";
import type { Validation, ValidationFeature } from "../api/types";
import {
  featuresOf,
  fileCheck,
  filesSummary,
  fileText,
  filterFiles,
  firstFile,
  problemLines,
  problemLinesOf,
  reconcile,
  type Selection,
  scenarioBlocks,
  scenarioChecked,
  scopeProblems,
  scopeSummary,
  selectEverything,
  selectedCount,
  selectionEntries,
  selectionOfEntries,
  selectionText,
  toggleFile,
  toggleScenario,
} from "./files";

const feature = (
  path: string,
  scenarios: string[],
  problem?: ValidationFeature["problem"],
): ValidationFeature => ({
  path,
  numberOfScenarios: scenarios.length,
  selected: true,
  scenario: scenarios.map((name, i) => ({ name, line: i * 4 + 3 })),
  ...(problem === undefined ? {} : { problem }),
});

const approvals = feature(
  "approvals.feature",
  ["Deploy waits", "Approval starts"],
  [{ type: "UNDEFINED-STEP", line: 14, reason: "no sentence matches" }],
);
const release = feature("release.feature", ["Bump", "Tag", "Notes"]);
const tag = feature("tag.feature", ["Tag starts"]);
const index = feature("index.yaml", []);
const values = feature("values.yaml", []);
const staging = feature("staging.preset.yaml", []);

const validation = (...features: ValidationFeature[]): Validation => ({
  state: features.some((f) => f.problem !== undefined) ? "INVALID" : "OK",
  feature: features,
});

const ok = validation(tag, values, release, index);
const invalid = validation(approvals, release, tag);
const withPresets = validation(tag, staging, values, release, index);

describe("TestFiles", () => {
  test.each<[string, () => unknown, unknown]>([
    [
      "feature files only",
      () => featuresOf(ok).map((f) => f.path),
      ["tag.feature", "release.feature"],
    ],
    [
      "the index, then the values, then the features in their order",
      () => filterFiles(ok, "").map((f) => f.path),
      ["index.yaml", "values.yaml", "tag.feature", "release.feature"],
    ],
    [
      "the presets after the values, before the features",
      () => filterFiles(withPresets, "").map((f) => f.path),
      ["index.yaml", "values.yaml", "staging.preset.yaml", "tag.feature", "release.feature"],
    ],
    [
      "filter by path, any case",
      () => filterFiles(ok, " REL ").map((f) => f.path),
      ["release.feature"],
    ],
    ["first file: the first with a problem", () => firstFile(invalid), "approvals.feature"],
    ["first file: else the first listed", () => firstFile(ok), "index.yaml"],
    ["first file: none", () => firstFile({ state: "OK" }), undefined],
    ["text: problems", () => fileText(approvals), "1 problem"],
    ["text: scenarios", () => fileText(release), "3 scenarios"],
    ["text: the index", () => fileText(index), "Project"],
    ["text: the values", () => fileText(values), "Shared values"],
    ["text: a preset", () => fileText(staging), "Preset"],
    [
      "problem lines carry the type, the line left out when absent",
      () =>
        problemLines(
          validation(
            feature(
              "a.feature",
              ["A"],
              [
                { type: "SYNTAX", line: 3, reason: "bad" },
                { type: "GROUP", reason: "worse" },
              ],
            ),
          ),
        ),
      [
        { type: "SYNTAX", path: "a.feature", line: 3, where: "a.feature:3", reason: "bad" },
        { type: "GROUP", path: "a.feature", where: "a.feature", reason: "worse" },
      ],
    ],
    [
      "summary: all valid",
      () => filesSummary(ok),
      "2 feature files, 4 scenarios. The index, the values and every feature file are valid.",
    ],
    [
      "summary: all valid, with presets",
      () => filesSummary(withPresets),
      "2 feature files, 4 scenarios. The index, the values, the presets and every feature file are valid.",
    ],
    [
      "summary: a file with problems",
      () => filesSummary(invalid),
      "1 problem in approvals.feature. Fix the file, then fetch again.",
    ],
    ["the problem lines of one file", () => problemLinesOf(invalid, "approvals.feature"), [14]],
    ["a file without problems has none", () => problemLinesOf(invalid, "tag.feature"), []],
  ])("%s", (_, act, expected) => {
    // Arrange (in the row)

    // Act
    const got = act();

    // Assert
    expect(got).toEqual(expected);
  });
});

describe("TestSelection", () => {
  const all = selectEverything(invalid);

  test.each<[string, () => Selection, Selection]>([
    [
      "everything is every file whole",
      () => selectEverything(invalid),
      { "approvals.feature": true, "release.feature": true, "tag.feature": true },
    ],
    [
      "nothing is every file empty",
      () => selectEverything(invalid, false),
      { "approvals.feature": [], "release.feature": [], "tag.feature": [] },
    ],
    [
      "a whole file toggled off is empty",
      () => toggleFile(all, release),
      { ...all, "release.feature": [] },
    ],
    [
      "an empty file toggled on is whole",
      () => toggleFile(selectEverything(invalid, false), release),
      { ...selectEverything(invalid, false), "release.feature": true },
    ],
    [
      "a scenario off leaves the others",
      () => toggleScenario(all, release, "Tag"),
      { ...all, "release.feature": ["Bump", "Notes"] },
    ],
    [
      "the last scenario back on makes the file whole",
      () => toggleScenario({ ...all, "release.feature": ["Bump", "Notes"] }, release, "Tag"),
      all,
    ],
    [
      "a scenario on in an empty file",
      () => toggleScenario(selectEverything(invalid, false), release, "Bump"),
      { ...selectEverything(invalid, false), "release.feature": ["Bump"] },
    ],
    [
      "reconcile keeps a choice where its scenarios remain",
      () => reconcile({ "release.feature": ["Bump", "Gone"], "tag.feature": [] }, invalid),
      { "approvals.feature": true, "release.feature": ["Bump"], "tag.feature": [] },
    ],
    [
      "reconcile keeps a whole file whole, drops a file that went",
      () => reconcile({ "release.feature": true, "old.feature": true }, invalid),
      selectEverything(invalid),
    ],
  ])("%s", (_, act, expected) => {
    // Arrange (in the row)

    // Act
    const got = act();

    // Assert
    expect(got).toEqual(expected);
  });

  test.each([
    { name: "whole", chosen: true as const, want: "all" },
    { name: "some", chosen: ["Bump"], want: "some" },
    { name: "none", chosen: [], want: "none" },
    { name: "unknown", chosen: undefined, want: "none" },
  ])("a file chosen $name is checked $want", ({ chosen, want }) => {
    // Arrange
    const selection: Selection = chosen === undefined ? {} : { "release.feature": chosen };

    // Act
    const got = fileCheck(selection, release);

    // Assert
    expect(got).toBe(want);
  });

  test.each([
    { chosen: true as const, name: "Tag", want: true },
    { chosen: ["Bump"], name: "Tag", want: false },
    { chosen: ["Bump"], name: "Bump", want: true },
  ])("scenario $name of $chosen is $want", ({ chosen, name, want }) => {
    // Arrange
    const selection: Selection = { "release.feature": chosen };

    // Act
    const got = scenarioChecked(selection, release, name);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestSelectionOfEntries", () => {
  const none = selectEverything(invalid, false);

  test.each<[string, string[], Selection, string[]]>([
    ["no entry is everything", [], selectEverything(invalid), []],
    ["a file entry is the file whole", ["tag.feature"], { ...none, "tag.feature": true }, []],
    [
      "scenario entries are those scenarios",
      ["release.feature:Notes", "release.feature:Bump"],
      { ...none, "release.feature": ["Notes", "Bump"] },
      [],
    ],
    [
      "every scenario of a file is the file whole",
      ["release.feature:Bump", "release.feature:Tag", "release.feature:Notes"],
      { ...none, "release.feature": true },
      [],
    ],
    [
      "a whole file wins over its scenarios",
      ["release.feature:Bump", "release.feature"],
      { ...none, "release.feature": true },
      [],
    ],
    [
      "a file or a scenario that went is dropped",
      ["gone.feature", "release.feature:Gone", "tag.feature"],
      { ...none, "tag.feature": true },
      ["gone.feature", "release.feature:Gone"],
    ],
  ])("%s", (_, entries, selection, dropped) => {
    // Arrange (in the row)

    // Act
    const got = selectionOfEntries(entries, invalid);

    // Assert
    expect(got).toEqual({ selection, dropped });
  });
});

describe("TestSelectionOfAFolderFile", () => {
  test("a file one folder down is named by its path, apart from the root's file of that name", () => {
    // Arrange
    const sub = feature("payments/release.feature", ["Refund", "Capture"]);
    const v = validation(release, sub);
    const entries = ["payments/release.feature:Refund"];

    // Act
    const got = selectionOfEntries(entries, v);

    // Assert
    expect(got).toEqual({
      selection: { "release.feature": [], "payments/release.feature": ["Refund"] },
      dropped: [],
    });
    expect(selectionEntries(got.selection, v)).toEqual(entries);
  });
});

describe("TestSelectionSummary", () => {
  test.each<[string, Selection, number, string, readonly string[] | undefined]>([
    ["everything", selectEverything(ok), 4, "All 2 files and 4 scenarios selected", []],
    [
      "one file whole, one partly",
      { "tag.feature": true, "release.feature": ["Bump", "Tag"] },
      3,
      "2 of 2 files, 3 of 4 scenarios selected",
      ["tag.feature", "release.feature:Bump", "release.feature:Tag"],
    ],
    [
      "a file off",
      { "tag.feature": [], "release.feature": true },
      3,
      "1 of 2 files, 3 of 4 scenarios selected",
      ["release.feature"],
    ],
    ["nothing", selectEverything(ok, false), 0, "Nothing selected", undefined],
  ])("%s", (_, selection, scenarios, text, entries) => {
    // Arrange (in the row)

    // Act
    const count = selectedCount(selection, ok);

    // Assert
    expect(count.scenarios).toBe(scenarios);
    expect(selectionText(selection, ok)).toBe(text);
    expect(selectionEntries(selection, ok)).toEqual(entries);
  });
});

describe("TestScopeProblems", () => {
  test.each<{
    name: string;
    selection: Selection;
    blocking: string[];
    notices: string[];
    summary: string;
  }>([
    {
      name: "a selected file's problems block",
      selection: selectEverything(invalid),
      blocking: ["approvals.feature"],
      notices: [],
      summary:
        "1 problem in approvals.feature. Fix them or deselect the feature files, then check again.",
    },
    {
      name: "a deselected file's problems are a notice",
      selection: { ...selectEverything(invalid), "approvals.feature": [] },
      blocking: [],
      notices: ["approvals.feature"],
      summary: "3 feature files, 6 scenarios. Every file the run reads is valid.",
    },
  ])("$name", ({ selection, blocking, notices, summary }) => {
    // Arrange (in the row)

    // Act
    const got = scopeProblems(invalid, selection);

    // Assert
    expect(got.blocking.map((l) => l.path)).toEqual(blocking);
    expect(got.notices.map((l) => l.path)).toEqual(notices);
    expect(scopeSummary(invalid, selection)).toBe(summary);
  });

  test.each<[string]>([["a problem in the index always blocks, and cannot be deselected"]])(
    "%s",
    () => {
      // Arrange
      const bad = validation(
        feature("index.yaml", [], [{ type: "INVALID-INDEX", reason: "bad" }]),
        tag,
      );
      const selection = selectEverything(bad, false);

      // Act
      const got = scopeProblems(bad, selection);

      // Assert
      expect(got.blocking.map((l) => l.path)).toEqual(["index.yaml"]);
      expect(scopeSummary(bad, selection)).toBe(
        "1 problem in index.yaml. Fix them, then check again.",
      );
    },
  );
});

describe("TestScenarioBlocks", () => {
  test.each<[string, string, ValidationFeature["scenario"], ReturnType<typeof scenarioBlocks>]>([
    [
      "tags and comments above a scenario are its lines; trailing blank lines are not",
      "@a\nFeature: F\n\n  # why\n  @b @c #note\n  Scenario: One\n    Given x\n\n\n  Scenario: Two\n    Given y\n",
      [
        { name: "One", line: 6 },
        { name: "Two", line: 10 },
      ],
      [
        { name: "One", tags: ["@a", "@b", "@c"], from: 4, to: 7 },
        { name: "Two", tags: ["@a"], from: 10, to: 11 },
      ],
    ],
    [
      "a Rule ends the scenario before it",
      "Feature: F\n  Scenario: One\n    Given x\n  Rule: R\n    Scenario: Two\n      Given y",
      [
        { name: "One", line: 2 },
        { name: "Two", line: 5 },
      ],
      [
        { name: "One", tags: [], from: 2, to: 3 },
        { name: "Two", tags: [], from: 5, to: 6 },
      ],
    ],
  ])("%s", (_, text, scenario, want) => {
    // Arrange
    const f: ValidationFeature = {
      path: "a.feature",
      numberOfScenarios: 2,
      selected: true,
      scenario,
    };

    // Act
    const got = scenarioBlocks(text, f);

    // Assert
    expect(got).toEqual(want);
  });
});
