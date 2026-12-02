import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { ApiError } from "../api/client";
import { arr } from "../api/decode";
import { decodeApiErrorBody, decodeCollectionParameter, decodeValidation } from "../api/decoders";
import type { ApiErrorBody, Validation } from "../api/types";
import {
  errorsUnder,
  featureText,
  filesSummary,
  filterCollections,
  filterFeatures,
  firstFile,
  freeName,
  holdsChoices,
  initialWizard,
  problemLines,
  problemLinesOf,
  stepsWithErrors,
  toExecutionCreate,
  unlistedParameterErrors,
  type WizardAction,
  type WizardState,
  type WizardStep,
  wizardReducer,
  workDirectoryOf,
} from "./wizard";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const ok: Validation = decodeValidation(await golden("validation-ok.json"));
const invalid: Validation = decodeValidation(await golden("validation-invalid.json"));
const scanned = arr(decodeCollectionParameter)(await golden("collection-parameter-list.json"));
const invalidRequest = decodeApiErrorBody(await golden("error/INVALID_REQUEST.json"));
const shuttingDown = decodeApiErrorBody(await golden("error/SHUTTING_DOWN.json"));
const pathNotFound = decodeApiErrorBody(await golden("error/PATH_NOT_FOUND.json"));

const nameTaken: ApiErrorBody = {
  code: "EXECUTION_NAME_TAKEN",
  reason: "the execution cannot be created",
  detail: [{ field: "name", code: "EXECUTION_NAME_TAKEN", reason: "used by a live execution" }],
};

const refused = (...detail: [string, string][]): ApiError =>
  new ApiError(400, {
    code: "INVALID_REQUEST",
    reason: "the execution cannot be created",
    detail: detail.map(([field, reason]) => ({ field, code: "INVALID_REQUEST", reason })),
  });

function filled(overrides: Partial<WizardState> = {}): WizardState {
  return {
    ...initialWizard(),
    name: "Release check",
    nameEdited: true,
    collection: "features",
    ...overrides,
  };
}

const atConfirm = (): WizardState =>
  filled({
    step: "confirm",
    validation: ok,
    scanned,
    parameters: { environment: "staging", replicas: "3" },
    busy: true,
  });

function run(state: WizardState, actions: WizardAction[]): WizardState {
  return actions.reduce(wizardReducer, state);
}

describe("TestWizardReducer", () => {
  test.each<[string, WizardState, WizardAction[], Partial<WizardState>]>([
    // The name follows the collection until it is edited.
    [
      "choosing a collection names the execution after it",
      initialWizard(),
      [{ type: "collection", value: "billing" }],
      { collection: "billing", name: "billing", nameEdited: false },
    ],
    [
      "a taken name gets the first free suffix",
      initialWizard(),
      [
        { type: "taken", names: ["billing", "billing 2"] },
        { type: "collection", value: "billing" },
      ],
      { name: "billing 3" },
    ],
    [
      "the list arriving later still renames",
      initialWizard(),
      [
        { type: "collection", value: "billing" },
        { type: "taken", names: ["billing"] },
      ],
      { name: "billing 2" },
    ],
    [
      "an edited name stays when the collection changes",
      initialWizard(),
      [
        { type: "collection", value: "billing" },
        { type: "name", value: "Mine" },
        { type: "collection", value: "deploy" },
      ],
      { name: "Mine", nameEdited: true, collection: "deploy" },
    ],
    [
      "another collection drops the old validation and scan",
      filled({ validation: ok, scanned }),
      [{ type: "collection", value: "deploy" }],
      { validation: undefined, scanned: undefined },
    ],
    [
      "another collection drops the old parameters, their changes and errors",
      filled({
        scanned,
        parameters: { replicas: "9" },
        changedParameters: ["replicas"],
        fieldErrors: { parameters: ["x"], "parameters.replicas": ["x"], name: ["y"] },
      }),
      [{ type: "collection", value: "deploy" }],
      { parameters: {}, changedParameters: [], fieldErrors: { name: ["y"] } },
    ],
    [
      "the same collection keeps its parameters",
      filled({ scanned, parameters: { replicas: "9" }, changedParameters: ["replicas"] }),
      [{ type: "collection", value: "features" }],
      { parameters: { replicas: "9" }, changedParameters: ["replicas"] },
    ],
    [
      "busy: the collection cannot change",
      filled({ busy: true }),
      [{ type: "collection", value: "deploy" }],
      { collection: "features" },
    ],
    // Tags.
    [
      "a tag is trimmed and lowered",
      filled(),
      [{ type: "tag-draft", value: " Release " }, { type: "tag-add" }],
      { tags: ["release"], tagDraft: "", fieldErrors: {} },
    ],
    [
      "an empty tag is no tag",
      filled(),
      [{ type: "tag-draft", value: "  " }, { type: "tag-add" }],
      { tags: [], fieldErrors: {} },
    ],
    [
      "a tag out of a-z, 0-9 and - is refused, the draft kept",
      filled(),
      [{ type: "tag-draft", value: "no space" }, { type: "tag-add" }],
      {
        tags: [],
        tagDraft: "no space",
        fieldErrors: { tags: ["A tag is 1 to 32 of a-z, 0-9 and -"] },
      },
    ],
    [
      "a tag over 32 characters is refused",
      filled(),
      [{ type: "tag-draft", value: "a".repeat(33) }, { type: "tag-add" }],
      { tags: [], fieldErrors: { tags: ["A tag is 1 to 32 of a-z, 0-9 and -"] } },
    ],
    [
      "a duplicate is refused",
      filled({ tags: ["cli"] }),
      [{ type: "tag-draft", value: "CLI" }, { type: "tag-add" }],
      { tags: ["cli"], fieldErrors: { tags: ["The tag cli is already there"] } },
    ],
    [
      "a sixth tag is refused",
      filled({ tags: ["a", "b", "c", "d", "e"] }),
      [{ type: "tag-draft", value: "f" }, { type: "tag-add" }],
      { tags: ["a", "b", "c", "d", "e"], fieldErrors: { tags: ["At most 5 tags"] } },
    ],
    [
      "removing a tag clears the tags' errors",
      filled({ tags: ["a", "b"], fieldErrors: { "tags.1": ["bad"], name: ["taken"] } }),
      [{ type: "tag-remove", tag: "a" }],
      { tags: ["b"], fieldErrors: { name: ["taken"] } },
    ],
    // The collection step.
    [
      "next on collection asks for the validation",
      filled({ formError: "old" }),
      [{ type: "next" }],
      { step: "collection", busy: true, formError: undefined },
    ],
    [
      "next on collection with a blank name, no collection and a long description: flagged",
      initialWizard(),
      [
        { type: "name", value: " " },
        { type: "description", value: "x".repeat(281) },
        { type: "next" },
      ],
      {
        step: "collection",
        busy: false,
        fieldErrors: {
          name: ["is required"],
          collection: ["Choose a collection"],
          description: ["At most 280 characters"],
        },
      },
    ],
    [
      "next on collection adds the typed tag first",
      filled({ tagDraft: "Release" }),
      [{ type: "next" }],
      { tags: ["release"], tagDraft: "", busy: true },
    ],
    [
      "next on collection with a refused typed tag: flagged, nothing asked",
      filled({ tagDraft: "no space" }),
      [{ type: "next" }],
      {
        tags: [],
        busy: false,
        fieldErrors: { tags: ["A tag is 1 to 32 of a-z, 0-9 and -"] },
      },
    ],
    [
      "a description of 280 characters passes",
      filled({ description: "é".repeat(280) }),
      [{ type: "next" }],
      { busy: true, fieldErrors: {} },
    ],
    [
      "validated moves to files and answers the collection's errors",
      filled({ busy: true, fieldErrors: { collection: ["1 file has problems"], name: ["taken"] } }),
      [{ type: "validated", validation: invalid }],
      { step: "files", busy: false, validation: invalid, fieldErrors: { name: ["taken"] } },
    ],
    [
      "validate rejected with PATH_NOT_FOUND: reason under collection",
      filled({ busy: true }),
      [{ type: "rejected", error: new ApiError(404, pathNotFound) }],
      { step: "collection", busy: false, fieldErrors: { collection: ["the path does not exist"] } },
    ],
    // The files step.
    [
      "INVALID on files: next is a no-op",
      filled({ step: "files", validation: invalid }),
      [{ type: "next" }],
      { step: "files", busy: false },
    ],
    [
      "check again re-validates in place",
      filled({ step: "files", validation: invalid }),
      [{ type: "check" }, { type: "validated", validation: ok }],
      { step: "files", busy: false, validation: ok },
    ],
    [
      "OK on files: next scans the parameters, then moves on",
      filled({ step: "files", validation: ok }),
      [{ type: "next" }, { type: "scanned", parameters: scanned }],
      { step: "parameters", busy: false, scanned, parameters: { environment: "dev" } },
    ],
    [
      "the scan fills a default, never a value the user gave",
      filled({ step: "files", validation: ok, parameters: { replicas: "4" } }),
      [{ type: "next" }, { type: "scanned", parameters: scanned }],
      { parameters: { environment: "dev", replicas: "4" } },
    ],
    [
      "the scan keeps a value the user cleared",
      filled({ step: "files", validation: ok, parameters: { environment: "" } }),
      [{ type: "next" }, { type: "scanned", parameters: scanned }],
      { parameters: { environment: "" } },
    ],
    [
      "a parameter named constructor takes its default",
      filled({ step: "files", validation: ok }),
      [
        { type: "next" },
        {
          type: "scanned",
          parameters: [
            { name: "constructor", numberOfScenarios: 1, schema: { type: "string" }, default: "a" },
          ],
        },
      ],
      { parameters: { constructor: "a" } },
    ],
    [
      "a parameter named constructor with no value needs one",
      filled({
        step: "parameters",
        scanned: [{ name: "constructor", numberOfScenarios: 1, schema: { type: "string" } }],
      }),
      [{ type: "next" }],
      { step: "parameters", fieldErrors: { "parameters.constructor": ["needs a value"] } },
    ],
    [
      "the scan rejected: a form error, still on files",
      filled({ step: "files", validation: ok, busy: true }),
      [{ type: "rejected", error: new TypeError("Failed to fetch") }],
      { step: "files", busy: false, formError: "Sauron is not answering." },
    ],
    // The parameters step.
    [
      "next with a parameter blank: flagged, unless a default stands in",
      filled({ step: "parameters", scanned, parameters: { replicas: " " } }),
      [{ type: "next" }],
      { step: "parameters", fieldErrors: { "parameters.replicas": ["needs a value"] } },
    ],
    [
      "next with values their schemas refuse: the server's words",
      filled({ step: "parameters", scanned, parameters: { environment: "qa", replicas: "9" } }),
      [{ type: "next" }],
      {
        step: "parameters",
        fieldErrors: {
          "parameters.environment": ["not one of dev, staging, prod"],
          "parameters.replicas": ["greater than 5"],
        },
      },
    ],
    [
      "next keeps a server error over the wizard's own",
      filled({
        step: "parameters",
        scanned,
        parameters: { replicas: "9" },
        fieldErrors: { "parameters.replicas": ["from the server"] },
      }),
      [{ type: "next" }],
      { step: "parameters", fieldErrors: { "parameters.replicas": ["from the server"] } },
    ],
    [
      "blur on a changed, refused value: its error",
      filled({ step: "parameters", scanned }),
      [
        { type: "parameter", name: "replicas", value: "0" },
        { type: "parameter-blur", name: "replicas" },
      ],
      { changedParameters: ["replicas"], fieldErrors: { "parameters.replicas": ["less than 1"] } },
    ],
    [
      "blur on an unchanged value: no error yet",
      filled({ step: "parameters", scanned }),
      [{ type: "parameter-blur", name: "replicas" }],
      { fieldErrors: {} },
    ],
    [
      "blur on a taken value: no error",
      filled({ step: "parameters", scanned, parameters: { replicas: "2" } }),
      [
        { type: "parameter", name: "replicas", value: "2" },
        { type: "parameter-blur", name: "replicas" },
      ],
      { fieldErrors: {} },
    ],
    [
      "blur keeps a server error",
      filled({
        step: "parameters",
        scanned,
        parameters: { replicas: "0" },
        changedParameters: ["replicas"],
        fieldErrors: { "parameters.replicas": ["from the server"] },
      }),
      [{ type: "parameter-blur", name: "replicas" }],
      { fieldErrors: { "parameters.replicas": ["from the server"] } },
    ],
    [
      "a value clears its parameter's error only",
      filled({
        step: "parameters",
        scanned,
        fieldErrors: { "parameters.environment": ["x"], "parameters.replicas": ["x"] },
      }),
      [{ type: "parameter", name: "replicas", value: "3" }],
      { parameters: { replicas: "3" }, fieldErrors: { "parameters.environment": ["x"] } },
    ],
    [
      "concurrency below 1 is flagged",
      filled({ step: "parameters", scanned: [] }),
      [{ type: "concurrency", value: 0 }, { type: "next" }],
      {
        step: "parameters",
        fieldErrors: { maximumConcurrency: ["is a whole number of at least 1"] },
      },
    ],
    [
      "every value given: next moves to confirm",
      filled({ step: "parameters", scanned, parameters: { environment: "prod", replicas: "1" } }),
      [{ type: "next" }],
      { step: "confirm", fieldErrors: {} },
    ],
    // Back.
    [
      "back walks the steps and keeps the fields",
      atConfirm(),
      [
        { type: "rejected", error: new ApiError(503, shuttingDown) },
        { type: "back" },
        { type: "back" },
      ],
      {
        step: "files",
        name: "Release check",
        parameters: { environment: "staging", replicas: "3" },
      },
    ],
    // Create rejected: each field on its step, the earliest shown.
    [
      "name, collection and maximumConcurrency: all kept, step moves to collection",
      atConfirm(),
      [{ type: "rejected", error: new ApiError(400, invalidRequest) }],
      {
        step: "collection",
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
      "409 on name → collection",
      atConfirm(),
      [{ type: "rejected", error: new ApiError(409, nameTaken) }],
      { step: "collection", fieldErrors: { name: ["used by a live execution"] } },
    ],
    [
      "parameters.replicas → parameters",
      atConfirm(),
      [{ type: "rejected", error: refused(["parameters.replicas", "needs a value"]) }],
      { step: "parameters", fieldErrors: { "parameters.replicas": ["needs a value"] } },
    ],
    [
      "parameters.region, not scanned → parameters, busy for the rescan",
      atConfirm(),
      [{ type: "rejected", error: refused(["parameters.region", "needs a value"]) }],
      { step: "parameters", busy: true, fieldErrors: { "parameters.region": ["needs a value"] } },
    ],
    [
      "a bare parameters error → parameters, busy for the rescan",
      atConfirm(),
      [{ type: "rejected", error: refused(["parameters", "is wrong"]) }],
      { step: "parameters", busy: true },
    ],
    [
      "the rescan lists the name: still on parameters, its error kept",
      atConfirm(),
      [
        { type: "rejected", error: refused(["parameters.region", "needs a value"]) },
        {
          type: "scanned",
          parameters: [
            ...scanned,
            { name: "region", numberOfScenarios: 1, schema: { type: "string" } },
          ],
        },
      ],
      { step: "parameters", busy: false, fieldErrors: { "parameters.region": ["needs a value"] } },
    ],
    [
      "tags.1 and description → collection",
      atConfirm(),
      [
        {
          type: "rejected",
          error: refused(["tags.1", "is a duplicate"], ["description", "too long"]),
        },
      ],
      {
        step: "collection",
        fieldErrors: { "tags.1": ["is a duplicate"], description: ["too long"] },
      },
    ],
    [
      "INVALID_COLLECTION with a validation → files",
      atConfirm(),
      [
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
      ],
      { step: "files", validation: invalid },
    ],
    [
      "503 SHUTTING_DOWN → formError, stays",
      atConfirm(),
      [{ type: "rejected", error: new ApiError(503, shuttingDown) }],
      { step: "confirm", busy: false, formError: "Sauron is shutting down.", fieldErrors: {} },
    ],
    ["submit off confirm is a no-op", filled(), [{ type: "submit" }], { busy: false }],
  ])("%s", (_, state, actions, expected) => {
    // Arrange
    const before = structuredClone(state);
    // Act
    const after = run(state, actions);
    // Assert
    for (const [key, value] of Object.entries(expected)) {
      expect([key, after[key as keyof WizardState]]).toEqual([key, value]);
    }
    expect(state).toEqual(before);
  });
});

describe("TestFreeName", () => {
  test.each<[string, string, string[], string]>([
    ["free", "billing", ["deploy"], "billing"],
    ["taken", "billing", ["billing"], "billing 2"],
    ["taken with a gap", "billing", ["billing", "billing 3"], "billing 2"],
    ["taken twice", "billing", ["billing", "billing 2"], "billing 3"],
  ])("%s", (_, base, taken, expected) => {
    // Arrange
    // Act
    const name = freeName(base, taken);
    // Assert
    expect(name).toBe(expected);
  });
});

describe("TestHoldsChoices", () => {
  test.each<[string, Partial<WizardState>, boolean]>([
    ["nothing chosen", {}, false],
    ["a collection", { collection: "billing" }, true],
    ["a tag being typed", { tagDraft: "re" }, true],
    ["a description", { description: "x" }, true],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const state = { ...initialWizard(), ...overrides };
    // Act
    const holds = holdsChoices(state);
    // Assert
    expect(holds).toBe(expected);
  });
});

describe("TestStepsWithErrors", () => {
  test.each<[string, Partial<WizardState>, WizardStep[]]>([
    ["none", {}, []],
    [
      "name, a parameter and an invalid validation",
      { fieldErrors: { name: ["x"], "parameters.replicas": ["y"] }, validation: invalid },
      ["collection", "parameters", "files"],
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
      "only the scanned parameters, tags and the trimmed description",
      {
        scanned,
        parameters: { replicas: "3", environment: "staging", stale: "x" },
        tags: ["release", "smoke"],
        description: "  The release candidate  ",
        maximumConcurrency: 4,
      },
      {
        name: "Release check",
        collection: "features",
        parameters: { environment: "staging", replicas: "3" },
        tags: ["release", "smoke"],
        description: "The release candidate",
        maximumConcurrency: 4,
      },
    ],
    [
      "nothing optional: no parameters, tags or description key",
      { parameters: { stale: "x" }, description: "  " },
      { name: "Release check", collection: "features", maximumConcurrency: 1 },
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

describe("TestValidationTexts", () => {
  test.each<[string, () => unknown, unknown]>([
    ["OK summary", () => filesSummary(ok), "5 files, 27 scenarios. Every file is valid."],
    [
      "INVALID summary",
      () => filesSummary(invalid),
      "1 problem in 1 of 5 files. Fix the file, then check again.",
    ],
    [
      "feature with a problem: its problems",
      () =>
        featureText({
          path: "a.feature",
          numberOfScenarios: 4,
          problem: invalid.feature?.[1]?.problem,
        }),
      "1 problem",
    ],
    [
      "feature without problems: its scenarios",
      () => featureText({ path: "a.feature", numberOfScenarios: 1 }),
      "1 scenario",
    ],
    [
      "the parameters file without problems: no count",
      () => featureText({ path: "parameters.json", numberOfScenarios: 0 }),
      "",
    ],
    ["first file: the first with a problem", () => firstFile(invalid), "approvals.feature"],
    ["first file: else the first", () => firstFile(ok), "gitlab/merge_request.feature"],
    ["first file: none", () => firstFile({ state: "OK" }), undefined],
    [
      "problem lines carry the type, the line left out when absent",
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
        { type: "SYNTAX", path: "a.feature", line: 3, where: "a.feature:3", reason: "bad" },
        { type: "GROUP", path: "a.feature", where: "a.feature", reason: "worse" },
      ],
    ],
    ["the problem lines of one file", () => problemLinesOf(invalid, "approvals.feature"), [14]],
    ["a file without problems has none", () => problemLinesOf(invalid, "release/tags.feature"), []],
    [
      "unlisted parameter errors: a bare one and a name not scanned",
      () =>
        unlistedParameterErrors(
          filled({
            scanned,
            fieldErrors: {
              parameters: ["a"],
              "parameters.region": ["b"],
              "parameters.replicas": ["c"],
              maximumConcurrency: ["d"],
            },
          }),
        ),
      ["a", "b"],
    ],
    [
      "filter collections by name, any case",
      () =>
        filterCollections(
          [
            { name: "billing", numberOfFeatures: 1 },
            { name: "Deploy", numberOfFeatures: 2 },
          ],
          " DEP ",
        ),
      [{ name: "Deploy", numberOfFeatures: 2 }],
    ],
    [
      "work directory from the configuration",
      () =>
        workDirectoryOf([{ key: "web.work_directory", value: "/home/dev/.sauron/collections" }]),
      "/home/dev/.sauron/collections",
    ],
    ["work directory absent", () => workDirectoryOf([{ key: "other", value: "x" }]), undefined],
    [
      "filter files by path, any case",
      () => filterFeatures(invalid, "GITLAB").map((f) => f.path),
      ["gitlab/merge_request.feature", "gitlab/schedules.feature"],
    ],
    [
      "errors under tags: tags and tags.<i>, not tagsx",
      () =>
        errorsUnder(
          filled({ fieldErrors: { tags: ["a"], "tags.2": ["b"], tagsx: ["c"] } }),
          "tags",
        ),
      ["a", "b"],
    ],
  ])("%s", (_, act, expected) => {
    // Arrange
    // Act
    const value = act();
    // Assert
    expect(value).toEqual(expected);
  });
});
