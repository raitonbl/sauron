import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { ApiError } from "../api/client";
import { decodeApiErrorBody, decodeInfo, decodeValidation } from "../api/decoders";
import type { ApiErrorBody, Info, Validation } from "../api/types";
import {
  canStart,
  featureText,
  filesSummary,
  filterCollections,
  filterFeatures,
  initialWizard,
  problemLines,
  problemsHeading,
  stepsWithErrors,
  toExecutionCreate,
  type WizardAction,
  type WizardState,
  type WizardStep,
  wizardReducer,
  workDirectoryOf,
} from "./wizard";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));
const ok: Validation = decodeValidation(await golden("validation-ok.json"));
const invalid: Validation = decodeValidation(await golden("validation-invalid.json"));
const invalidRequest = decodeApiErrorBody(await golden("error/INVALID_REQUEST.json"));
const shuttingDown = decodeApiErrorBody(await golden("error/SHUTTING_DOWN.json"));
const pathNotFound = decodeApiErrorBody(await golden("error/PATH_NOT_FOUND.json"));

const reportInUse: ApiErrorBody = {
  code: "REPORT_DIRECTORY_IN_USE",
  reason: "the report directory is used by a live execution",
  detail: [
    {
      field: "reportDirectory",
      code: "REPORT_DIRECTORY_IN_USE",
      reason: "the report directory is used by a live execution",
    },
  ],
};

const concurrencyOnly: ApiErrorBody = {
  code: "INVALID_REQUEST",
  reason: "the execution cannot be created",
  detail: [
    { field: "maximumConcurrency", code: "CONCURRENCY_ABOVE_LIMIT", reason: "above the limit" },
  ],
};

function filled(overrides: Partial<WizardState> = {}): WizardState {
  return {
    ...initialWizard(info),
    name: "Release check",
    collection: "features",
    reportDirectory: "/home/dev/cli/reports/release-check",
    ...overrides,
  };
}

const atConfiguration = (): WizardState =>
  filled({ step: "configuration", validation: ok, busy: true });

describe("TestWizardReducer", () => {
  test.each<[string, WizardState, WizardAction, Partial<WizardState>]>([
    [
      "edit clears that field's errors only",
      filled({ fieldErrors: { name: ["taken"], collection: ["missing"] } }),
      { type: "edit", field: "name", value: "Other" },
      { name: "Other", fieldErrors: { collection: ["missing"] } },
    ],
    [
      "next on details waits for the validation",
      filled({ formError: "old" }),
      { type: "next" },
      { step: "details", busy: true, formError: undefined },
    ],
    [
      "next on details with a blank name and report: both flagged, the validation still runs",
      filled({ name: "  ", reportDirectory: "", fieldErrors: { collection: ["missing"] } }),
      { type: "next" },
      {
        step: "details",
        busy: true,
        fieldErrors: {
          collection: ["missing"],
          name: ["is required"],
          reportDirectory: ["is required"],
        },
      },
    ],
    [
      "validated OK moves to files",
      filled({ busy: true, fieldErrors: { collection: ["1 file has problems"], name: ["taken"] } }),
      { type: "validated", validation: ok },
      { step: "files", busy: false, validation: ok, fieldErrors: { name: ["taken"] } },
    ],
    [
      "validated INVALID moves to files",
      filled({ busy: true }),
      { type: "validated", validation: invalid },
      { step: "files", validation: invalid },
    ],
    [
      "INVALID on files: next is a no-op",
      filled({ step: "files", validation: invalid }),
      { type: "next" },
      { step: "files" },
    ],
    [
      "OK on files: next moves to configuration",
      filled({ step: "files", validation: ok }),
      { type: "next" },
      { step: "configuration" },
    ],
    [
      "validate rejected with PATH_NOT_FOUND: reason under collection, stays on details",
      filled({ busy: true }),
      { type: "rejected", error: new ApiError(404, pathNotFound) },
      { step: "details", busy: false, fieldErrors: { collection: ["the path does not exist"] } },
    ],
    [
      "validate rejected with a collection detail: its reason under collection",
      filled({ busy: true }),
      {
        type: "rejected",
        error: new ApiError(400, {
          code: "INVALID_REQUEST",
          reason: "the collection cannot be validated",
          detail: [{ field: "collection", code: "PATH_NOT_FOUND", reason: "no such collection" }],
        }),
      },
      { step: "details", busy: false, fieldErrors: { collection: ["no such collection"] } },
    ],
    [
      "400 with detail on name, collection and maximumConcurrency: all three kept, step moves to the first one",
      atConfiguration(),
      { type: "rejected", error: new ApiError(400, invalidRequest) },
      {
        step: "details",
        busy: false,
        fieldErrors: {
          name: ["used by a live execution"],
          collection: ["1 file has problems"],
          maximumConcurrency: ["above the limit of 10"],
        },
        formError: undefined,
        validation: invalidRequest.validation,
      },
    ],
    [
      "409 with one detail on reportDirectory → details",
      atConfiguration(),
      { type: "rejected", error: new ApiError(409, reportInUse) },
      {
        step: "details",
        fieldErrors: { reportDirectory: ["the report directory is used by a live execution"] },
      },
    ],
    [
      "INVALID_COLLECTION on collection with a validation → files",
      atConfiguration(),
      {
        type: "rejected",
        error: new ApiError(409, {
          code: "INVALID_COLLECTION",
          reason: "1 file has problems",
          detail: [
            { field: "collection", code: "INVALID_COLLECTION", reason: "1 file has problems" },
          ],
          validation: invalid,
        }),
      },
      { step: "files", validation: invalid, fieldErrors: { collection: ["1 file has problems"] } },
    ],
    [
      "detail on maximumConcurrency only → stays on configuration",
      atConfiguration(),
      { type: "rejected", error: new ApiError(400, concurrencyOnly) },
      { step: "configuration", fieldErrors: { maximumConcurrency: ["above the limit"] } },
    ],
    [
      "503 SHUTTING_DOWN → formError",
      atConfiguration(),
      { type: "rejected", error: new ApiError(503, shuttingDown) },
      {
        step: "configuration",
        busy: false,
        formError: "Sauron is shutting down.",
        fieldErrors: {},
      },
    ],
    [
      "an error that is no ApiError → formError 'Sauron is not answering.'",
      atConfiguration(),
      { type: "rejected", error: new TypeError("Failed to fetch") },
      { step: "configuration", formError: "Sauron is not answering." },
    ],
    [
      "back from files keeps the fields",
      filled({ step: "files", validation: ok, parameters: [{ key: "version", value: "0.1.0" }] }),
      { type: "back" },
      {
        step: "details",
        name: "Release check",
        collection: "features",
        reportDirectory: "/home/dev/cli/reports/release-check",
        parameters: [{ key: "version", value: "0.1.0" }],
      },
    ],
    [
      "parameter edit clears the parameters' errors",
      filled({
        parameters: [{ key: "bad key", value: "x" }],
        fieldErrors: { "parameters.bad key": ["invalid"], name: ["taken"] },
      }),
      { type: "parameter-edit", index: 0, parameter: { key: "good", value: "x" } },
      { parameters: [{ key: "good", value: "x" }], fieldErrors: { name: ["taken"] } },
    ],
    [
      "concurrency clears its errors",
      filled({ step: "configuration", fieldErrors: { maximumConcurrency: ["above"] } }),
      { type: "concurrency", value: 4 },
      { maximumConcurrency: 4, fieldErrors: {} },
    ],
  ])("%s", (_, state, action, expected) => {
    // Arrange
    const before = structuredClone(state);
    // Act
    const after = wizardReducer(state, action);
    // Assert
    expect(after).toMatchObject(expected);
    for (const [key, value] of Object.entries(expected)) {
      expect(after[key as keyof WizardState]).toEqual(value);
    }
    expect(state).toEqual(before);
  });
});

describe("TestCanStart", () => {
  const ready = (): WizardState => filled({ step: "configuration", validation: ok });
  test.each<[string, WizardState, boolean]>([
    ["OK and every required field", ready(), true],
    ["blank name: the server would refuse it", { ...ready(), name: " " }, false],
    ["empty report directory", { ...ready(), reportDirectory: "" }, false],
    ["files not OK", { ...ready(), validation: invalid }, false],
    ["busy", { ...ready(), busy: true }, false],
    ["concurrency below 1", { ...ready(), maximumConcurrency: 0 }, false],
  ])("%s", (_, state, want) => {
    // Arrange
    // Act
    const got = canStart(state);
    // Assert
    expect(got).toBe(want);
  });
});

describe("TestStepsWithErrors", () => {
  test.each<[string, Partial<WizardState>, WizardStep[]]>([
    ["none", {}, []],
    [
      "name, concurrency and an invalid validation",
      { fieldErrors: { name: ["x"], maximumConcurrency: ["y"] }, validation: invalid },
      ["details", "configuration", "files"],
    ],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const state = filled(overrides);
    // Act
    const steps = stepsWithErrors(state);
    // Assert
    expect([...steps].sort()).toEqual([...expected].sort());
  });
});

describe("TestToExecutionCreate", () => {
  test.each<[string, Partial<WizardState>, Record<string, unknown>]>([
    [
      "empty-key parameters are left out",
      {
        parameters: [
          { key: "version", value: "0.1.0" },
          { key: "", value: "x" },
        ],
        maximumConcurrency: 4,
      },
      {
        name: "Release check",
        collection: "features",
        reportDirectory: "/home/dev/cli/reports/release-check",
        parameters: { version: "0.1.0" },
        maximumConcurrency: 4,
      },
    ],
    [
      "no parameters: no parameters key",
      {},
      {
        name: "Release check",
        collection: "features",
        reportDirectory: "/home/dev/cli/reports/release-check",
        maximumConcurrency: 1,
      },
    ],
    [
      "empty report directory is still sent",
      { reportDirectory: "" },
      {
        name: "Release check",
        collection: "features",
        reportDirectory: "",
        maximumConcurrency: 1,
      },
    ],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const state = filled(overrides);
    // Act
    const body = toExecutionCreate(state);
    // Assert
    expect(body).toEqual(expected as never);
  });
});

describe("TestFilesSummary", () => {
  test.each<[string, Validation, string]>([
    ["validation-invalid.json", invalid, "5 files, 27 scenarios. 4 files are valid."],
    [
      "one file, one scenario, valid",
      { state: "OK", feature: [{ path: "a.feature", numberOfScenarios: 1 }] },
      "1 file, 1 scenario. 1 file is valid.",
    ],
  ])("%s", (_, validation, expected) => {
    // Arrange
    // Act
    const text = filesSummary(validation);
    // Assert
    expect(text).toBe(expected);
  });
});

describe("TestValidationTexts", () => {
  test.each<[string, () => unknown, unknown]>([
    [
      "feature with a problem",
      () =>
        featureText({
          path: "a.feature",
          numberOfScenarios: 4,
          problem: invalid.feature?.[1]?.problem,
        }),
      "4 scenarios, 1 error",
    ],
    [
      "feature without problems",
      () => featureText({ path: "a.feature", numberOfScenarios: 1 }),
      "1 scenario",
    ],
    ["problems heading", () => problemsHeading(invalid), "1 validation error in 1 file"],
    [
      "problem lines, line left out when absent",
      () =>
        problemLines({
          state: "INVALID",
          feature: [
            {
              path: "a.feature",
              numberOfScenarios: 1,
              problem: [
                { type: "SYNTAX", line: 3, reason: "bad" },
                { type: "GROUP", reason: "worse" },
              ],
            },
          ],
        }),
      [
        { where: "a.feature:3", reason: "bad" },
        { where: "a.feature", reason: "worse" },
      ],
    ],
    [
      "filter collections by name, any case",
      () => filterCollections([{ name: "billing" }, { name: "Deploy" }], " DEP "),
      [{ name: "Deploy" }],
    ],
    [
      "work directory from the configuration",
      () =>
        workDirectoryOf([{ key: "web.work_directory", value: "/home/dev/.sauron/collections" }]),
      "/home/dev/.sauron/collections",
    ],
    ["work directory absent", () => workDirectoryOf([{ key: "other", value: "x" }]), undefined],
    [
      "filter by path, any case",
      () => filterFeatures(invalid, "GITLAB").map((f) => f.path),
      ["gitlab/merge_request.feature", "gitlab/schedules.feature"],
    ],
  ])("%s", (_, act, expected) => {
    // Arrange
    // Act
    const value = act();
    // Assert
    expect(value).toEqual(expected);
  });
});
