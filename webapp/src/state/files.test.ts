import { describe, expect, test } from "bun:test";
import type { Validation, ValidationFeature } from "../api/types";
import {
  featuresOf,
  fileCheck,
  filesSummary,
  fileText,
  filterFiles,
  firstFile,
  narrowedText,
  problemLines,
  problemLinesOf,
  reconcile,
  type Selection,
  scenarioAt,
  scenarioChecked,
  scenarioLines,
  scopeLock,
  scopeProblems,
  scopeRows,
  scopeSummary,
  scopeTags,
  selectEverything,
  selectedCount,
  selectionEntries,
  selectionOfEntries,
  selectionSummary,
  selectionText,
  shownCount,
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
  test.each<[string, Selection, number, string, string, readonly string[] | undefined]>([
    [
      "everything",
      selectEverything(ok),
      4,
      "All 4 scenarios selected, in 2 files",
      "All 2 files, 4 scenarios",
      [],
    ],
    [
      "one file whole, one partly",
      { "tag.feature": true, "release.feature": ["Bump", "Tag"] },
      3,
      "3 of 4 scenarios selected, in 2 files",
      "2 of 2 files, 3 of 4 scenarios",
      ["tag.feature", "release.feature:Bump", "release.feature:Tag"],
    ],
    [
      "a file off: the files counted are the ones with a selection",
      { "tag.feature": [], "release.feature": true },
      3,
      "3 of 4 scenarios selected, in 1 file",
      "1 of 2 files, 3 of 4 scenarios",
      ["release.feature"],
    ],
    [
      "nothing",
      selectEverything(ok, false),
      0,
      "No scenario selected",
      "0 of 2 files, 0 of 4 scenarios",
      undefined,
    ],
  ])("%s", (_, selection, scenarios, text, summary, entries) => {
    // Arrange (in the row)

    // Act
    const count = selectedCount(selection, ok);

    // Assert
    expect(count.scenarios).toBe(scenarios);
    expect(selectionText(selection, ok)).toBe(text);
    expect(selectionSummary(selection, ok)).toBe(summary);
    expect(selectionEntries(selection, ok)).toEqual(entries);
  });
});

describe("TestScopeProblems", () => {
  const badIndex = feature("index.yaml", [], [{ type: "INVALID-INDEX", reason: "bad" }]);
  const badTag = feature("tag.feature", ["Tag starts"], [{ type: "SYNTAX", line: 3, reason: "x" }]);

  test.each<{
    name: string;
    validation: Validation;
    off: string[];
    blocking: string[];
    notices: string[];
    summary: string;
    lock: string | undefined;
  }>([
    {
      name: "a selected file's problems block",
      validation: invalid,
      off: [],
      blocking: ["approvals.feature"],
      notices: [],
      summary:
        "1 problem in approvals.feature, which is selected. Fix the file or deselect it, then check again.",
      lock: "Fix or deselect approvals.feature to continue",
    },
    {
      name: "a deselected file's problems are a notice",
      validation: invalid,
      off: ["approvals.feature"],
      blocking: [],
      notices: ["approvals.feature"],
      summary: "3 files, 6 scenarios. Every selected file is valid.",
      lock: undefined,
    },
    {
      name: "no problem anywhere",
      validation: ok,
      off: [],
      blocking: [],
      notices: [],
      summary: "2 files, 4 scenarios. Every file is valid.",
      lock: undefined,
    },
    {
      name: "two selected files with problems",
      validation: validation(approvals, badTag),
      off: [],
      blocking: ["approvals.feature", "tag.feature"],
      notices: [],
      summary:
        "2 problems in approvals.feature, tag.feature, which are selected. Fix the files or deselect them, then check again.",
      lock: "Fix or deselect approvals.feature, tag.feature to continue",
    },
    {
      name: "a problem in the index blocks, and the index cannot be deselected",
      validation: validation(badIndex, tag),
      off: [],
      blocking: ["index.yaml"],
      notices: [],
      summary: "1 problem in index.yaml. Fix the file, then check again.",
      lock: "Fix index.yaml to continue",
    },
    {
      name: "the index and a feature file: the index is the one to fix first",
      validation: validation(badIndex, approvals, tag),
      off: [],
      blocking: ["index.yaml", "approvals.feature"],
      notices: [],
      summary:
        "2 problems in index.yaml, approvals.feature. Fix the files or deselect the feature files, then check again.",
      lock: "Fix index.yaml to continue",
    },
    {
      name: "nothing selected: told before any problem",
      validation: validation(badIndex, tag),
      off: ["tag.feature"],
      blocking: ["index.yaml"],
      notices: [],
      summary: "1 problem in index.yaml. Fix the file, then check again.",
      lock: "Tick at least one scenario to continue",
    },
  ])("$name", ({ validation: v, off, blocking, notices, summary, lock }) => {
    // Arrange
    const selection = { ...selectEverything(v), ...Object.fromEntries(off.map((p) => [p, []])) };

    // Act
    const got = scopeProblems(v, selection);

    // Assert
    expect(got.blocking.map((l) => l.path)).toEqual(blocking);
    expect(got.notices.map((l) => l.path)).toEqual(notices);
    expect(scopeSummary(v, selection)).toBe(summary);
    expect(scopeLock(v, selection)).toBe(lock);
  });
});

// What the validation says of each scenario: its tags, its feature's included, and its lines.
const tagged: Validation = {
  state: "OK",
  feature: [
    {
      path: "release.feature",
      numberOfScenarios: 2,
      selected: true,
      scenario: [
        { name: "Bump", line: 4, firstLine: 4, lastLine: 5, tags: ["@release"] },
        { name: "Tag", line: 8, firstLine: 7, lastLine: 9, tags: ["@release", "@nightly"] },
      ],
    },
    {
      path: "approvals.feature",
      numberOfScenarios: 1,
      selected: true,
      scenario: [{ name: "Approve", line: 3 }],
    },
    // A file whose scenarios the validation did not name.
    { path: "whole.feature", numberOfScenarios: 3, selected: true },
    { path: "index.yaml", numberOfScenarios: 0, selected: true },
  ],
};

describe("TestScenarioLines", () => {
  test.each<[string, number, string | undefined]>([
    ["a tag line is its scenario's", 7, "Tag"],
    ["the last step is its scenario's", 5, "Bump"],
    ["a line between two scenarios is no one's", 6, undefined],
  ])("%s", (_, line, want) => {
    // Arrange
    const [release] = featuresOf(tagged);

    // Act
    const got = release === undefined ? undefined : scenarioAt(release, line);

    // Assert
    expect(got?.name).toBe(want);
  });

  test.each<
    [string, { name: string; line: number; firstLine?: number; lastLine?: number }, number[]]
  >([
    ["the lines the validation gives", { name: "Tag", line: 8, firstLine: 7, lastLine: 9 }, [7, 9]],
    ["no lines given: its own line", { name: "Approve", line: 3 }, [3, 3]],
  ])("%s", (_, scenario, want) => {
    // Arrange (in the row)

    // Act
    const got = scenarioLines(scenario);

    // Assert
    expect([got.from, got.to]).toEqual(want);
  });
});

describe("TestScopeRows", () => {
  const partly: Selection = {
    "release.feature": ["Tag"],
    "approvals.feature": [],
    "whole.feature": true,
  };

  test.each<{
    name: string;
    query: string;
    tags: string[];
    only?: Selection;
    want: [string, string[]][];
    shown: number;
  }>([
    {
      name: "no filter: every feature file, the index left out",
      query: "",
      tags: [],
      want: [
        ["release.feature", ["Bump", "Tag"]],
        ["approvals.feature", ["Approve"]],
        ["whole.feature", []],
      ],
      shown: 6,
    },
    {
      name: "a search by scenario name, any case",
      query: " TAG ",
      tags: [],
      want: [["release.feature", ["Tag"]]],
      shown: 1,
    },
    {
      name: "a search by file shows its every scenario",
      query: "release",
      tags: [],
      want: [["release.feature", ["Bump", "Tag"]]],
      shown: 2,
    },
    {
      name: "a tag: the scenarios that carry it",
      query: "",
      tags: ["@nightly"],
      want: [["release.feature", ["Tag"]]],
      shown: 1,
    },
    {
      name: "two tags: either",
      query: "",
      tags: ["@nightly", "@release"],
      want: [["release.feature", ["Bump", "Tag"]]],
      shown: 2,
    },
    {
      name: "a tag and a search: both",
      query: "bump",
      tags: ["@nightly"],
      want: [],
      shown: 0,
    },
    {
      name: "Show selected: the scenarios ticked, and a whole file that is",
      query: "",
      tags: [],
      only: partly,
      want: [
        ["release.feature", ["Tag"]],
        ["whole.feature", []],
      ],
      shown: 4,
    },
  ])("$name", ({ query, tags, only, want, shown }) => {
    // Arrange (in the row)

    // Act
    const rows = scopeRows(tagged, query, tags, only);

    // Assert
    expect(rows.map((r) => [r.file.path, [...r.scenarios]])).toEqual(want);
    expect(shownCount(rows)).toBe(shown);
  });

  test.each<[string]>([["the tags of the project, each once, sorted"]])("%s", () => {
    // Arrange
    // Act
    const got = scopeTags(tagged);

    // Assert
    expect(got).toEqual(["@nightly", "@release"]);
  });
});

describe("TestNarrowedText", () => {
  const all = selectEverything(tagged);

  test.each<{
    name: string;
    selection: Selection;
    query: string;
    tags: string[];
    onlySelected: boolean;
    want: string;
  }>([
    {
      name: "one tag, everything selected",
      selection: all,
      query: "",
      tags: ["@release"],
      onlySelected: false,
      want: 'Showing 2 of 6 scenarios, tagged @release. All 6 are still selected. "Only these 2" keeps just the ones shown.',
    },
    {
      name: "several tags and a search, some selected",
      selection: { ...all, "whole.feature": [] },
      query: "tag",
      tags: ["@release", "@nightly"],
      onlySelected: false,
      want: 'Showing 1 of 6 scenarios, tagged @release or @nightly, matching "tag". 3 are still selected. "Only these 1" keeps just the ones shown.',
    },
    {
      name: "a search that shows nothing, one selected",
      selection: { "approvals.feature": true },
      query: "zzz",
      tags: [],
      onlySelected: false,
      want: 'Showing 0 of 6 scenarios, matching "zzz". 1 is still selected.',
    },
    {
      name: "nothing selected",
      selection: selectEverything(tagged, false),
      query: "bump",
      tags: [],
      onlySelected: false,
      want: 'Showing 1 of 6 scenarios, matching "bump". None is selected. "Only these 1" keeps just the ones shown.',
    },
    {
      name: "Show selected alone",
      selection: { "release.feature": ["Tag"] },
      query: "",
      tags: [],
      onlySelected: true,
      want: "Showing 1 of 6 scenarios, selected only.",
    },
    {
      name: "Show selected with a tag",
      selection: all,
      query: "",
      tags: ["@nightly"],
      onlySelected: true,
      want: 'Showing 1 of 6 scenarios, tagged @nightly, selected only. "Only these 1" keeps just the ones shown.',
    },
  ])("$name", ({ selection, query, tags, onlySelected, want }) => {
    // Arrange
    const rows = scopeRows(tagged, query, tags, onlySelected ? selection : undefined);

    // Act
    const got = narrowedText(tagged, selection, rows, { query, tags, onlySelected });

    // Assert
    expect(got).toBe(want);
  });
});
