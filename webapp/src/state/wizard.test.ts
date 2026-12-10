import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeExecution,
  decodePreset,
  decodeProjectParameter,
  decodeValidation,
} from "../api/decoders";
import type { Execution, Validation } from "../api/types";
import { selectEverything } from "./files";
import {
  errorsUnder,
  freeName,
  holdsChoices,
  initialWizard,
  nextLock,
  stepsWithErrors,
  toExecutionCreate,
  unlistedParameterErrors,
  type WizardAction,
  type WizardState,
  type WizardStep,
  wizardReducer,
} from "./wizard";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const ok: Validation = decodeValidation(await golden("validation-ok.json"));
// Only a feature file has a problem, so it can be deselected; the golden one's index has one too.
const invalid: Validation = {
  state: "INVALID",
  feature: [
    {
      path: "approvals.feature",
      numberOfScenarios: 4,
      selected: true,
      problem: [{ type: "UNDEFINED-STEP", line: 14, reason: "no sentence matches" }],
    },
    { path: "tags.feature", numberOfScenarios: 6, selected: true },
  ],
};
const scanned = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
// production and staging both set environment; neither sets replicas.
const presets = arr(decodePreset)(await golden("project-preset-list.json"));
const invalidRequest = decodeApiErrorBody(await golden("error/INVALID_REQUEST.json"));
const shuttingDown = decodeApiErrorBody(await golden("error/SHUTTING_DOWN.json"));

// Two scenarios in one file, so a choice can be partial.
const named: Validation = {
  state: "OK",
  feature: [
    {
      path: "release.feature",
      numberOfScenarios: 2,
      selected: true,
      scenario: [
        { name: "Bump", line: 3 },
        { name: "Tag", line: 8 },
      ],
    },
  ],
};

// A finished execution that ran one scenario of release.feature and one that is gone.
const source: Execution = {
  ...decodeExecution(await golden("execution.json")),
  state: "FAILED",
  scenario: ["release.feature:Tag", "release.feature:Gone"],
  parameters: { environment: "staging", replicas: "3" },
  // Ran no preset: the golden's would claim environment's value.
  presetParameters: undefined,
};

const refused = (...detail: [string, string][]): ApiError =>
  new ApiError(400, {
    code: "INVALID_REQUEST",
    reason: "the execution cannot be created",
    detail: detail.map(([field, reason]) => ({ field, code: "INVALID_REQUEST", reason })),
  });

const commitChanged = new ApiError(409, {
  code: "COMMIT_CHANGED",
  reason: "the project is no longer at that commit",
});

function opened(overrides: Partial<WizardState> = {}): WizardState {
  const state = wizardReducer(initialWizard("features"), {
    type: "opened",
    commit: "4f2a",
    validation: ok,
  });
  return { ...state, ...overrides };
}

const atConfirm = (): WizardState =>
  opened({
    step: "confirm",
    scanned,
    parameters: { environment: "staging", replicas: "3" },
    busy: true,
  });

function run(state: WizardState, actions: WizardAction[]): WizardState {
  return actions.reduce(wizardReducer, state);
}

describe("TestWizardReducer", () => {
  test.each<[string, WizardState, WizardAction[], Partial<WizardState>]>([
    [
      "the name starts as the project's and follows the taken names",
      initialWizard("features"),
      [{ type: "taken", names: ["features", "features 2"] }],
      { name: "features 3" },
    ],
    [
      "an edited name stays when the taken names arrive",
      initialWizard("features"),
      [
        { type: "name", value: "Mine" },
        { type: "taken", names: ["features"] },
      ],
      { name: "Mine", nameEdited: true },
    ],
    [
      "a retry starts from its source, with the source's name",
      initialWizard("features", source),
      [],
      {
        name: "Release check",
        nameEdited: false,
        description: "The release candidate, before the tag",
        parameters: { environment: "staging", replicas: "3" },
        maximumConcurrency: 4,
        retry: {
          id: source.id,
          name: "Release check",
          scenario: source.scenario,
        },
      },
    ],
    [
      "a retry proposes a free name from its source's",
      initialWizard("features", source),
      [{ type: "taken", names: ["features", "Release check"] }],
      { name: "Release check 2" },
    ],
    [
      "opening a retry selects its source's entries and tells the ones that went",
      initialWizard("features", source),
      [{ type: "opened", commit: "4f2a", validation: named }],
      {
        selection: { "release.feature": ["Tag"] },
        retry: {
          id: source.id,
          name: "Release check",
          scenario: source.scenario,
          dropped: ["release.feature:Gone"],
          kept: source.scenario.filter((e) => e !== "release.feature:Gone"),
          seeded: { "release.feature": ["Tag"] },
        },
      },
    ],
    [
      "opening a retry again keeps the choice made since",
      initialWizard("features", source),
      [
        { type: "opened", commit: "4f2a", validation: named },
        { type: "select-scenario", path: "release.feature", name: "Bump" },
        { type: "opened", commit: "9be0", validation: named },
      ],
      { selection: { "release.feature": true } },
    ],
    [
      "the source's parameter values beat the shared values and the defaults",
      initialWizard("features", source),
      [
        { type: "opened", commit: "4f2a", validation: named },
        { type: "next" },
        {
          type: "scanned",
          parameters: scanned.map((p) => ({ ...p, value: "shared", default: "fallback" })),
          presets: [],
        },
      ],
      { step: "parameters", parameters: { environment: "staging", replicas: "3" } },
    ],
    [
      "opening selects every file and keeps the commit",
      initialWizard("features"),
      [{ type: "opened", commit: "4f2a", validation: ok }],
      { commit: "4f2a", validation: ok, busy: false },
    ],
    [
      "opening again keeps a partial choice that still holds",
      opened({ validation: named, selection: { "release.feature": ["Bump"] } }),
      [{ type: "opened", commit: "9be0", validation: named }],
      { commit: "9be0", selection: { "release.feature": ["Bump"] } },
    ],
    [
      "opening at another commit forgets the scanned parameters",
      opened({ scanned }),
      [{ type: "opened", commit: "9be0", validation: ok }],
      { scanned: undefined },
    ],
    [
      "opening at the same commit keeps them",
      opened({ scanned }),
      [{ type: "opened", commit: "4f2a", validation: ok }],
      { scanned },
    ],
    [
      "selecting none, then a scenario",
      opened({ validation: named }),
      [
        { type: "select-all", on: false },
        { type: "select-scenario", path: "release.feature", name: "Tag" },
      ],
      { selection: { "release.feature": ["Tag"] } },
    ],
    [
      "a file toggled twice is whole again",
      opened({ validation: named, selection: { "release.feature": true } }),
      [
        { type: "select-file", path: "release.feature" },
        { type: "select-file", path: "release.feature" },
      ],
      { selection: { "release.feature": true } },
    ],
    [
      "selecting the shown adds a partly shown file's scenarios",
      opened({ validation: named }),
      [
        { type: "select-all", on: false },
        { type: "select-shown", shown: [{ path: "release.feature", scenarios: ["Tag"] }] },
      ],
      { selection: { "release.feature": ["Tag"] } },
    ],
    [
      "selecting the shown selects a wholly shown file whole",
      opened({ validation: named, selection: { "release.feature": ["Bump"] } }),
      [
        {
          type: "select-shown",
          shown: [{ path: "release.feature", scenarios: ["Bump", "Tag"] }],
        },
      ],
      { selection: { "release.feature": true } },
    ],
    [
      "only the shown: what else was selected is not any more",
      opened({ validation: named }),
      [{ type: "select-only", shown: [{ path: "release.feature", scenarios: ["Tag"] }] }],
      { selection: { "release.feature": ["Tag"] } },
    ],
    [
      "only the shown, a file shown whole: selected whole",
      opened({ validation: named, selection: { "release.feature": ["Bump"] } }),
      [{ type: "select-only", shown: [{ path: "release.feature", scenarios: ["Bump", "Tag"] }] }],
      { selection: { "release.feature": true } },
    ],
    [
      "a choice clears the scenario error",
      opened({
        fieldErrors: { scenario: ["Tick at least one scenario to continue"], name: ["x"] },
      }),
      [{ type: "select-all", on: true }],
      { fieldErrors: { name: ["x"] } },
    ],
    [
      "next with nothing selected refuses",
      opened(),
      [{ type: "select-all", on: false }, { type: "next" }],
      {
        step: "scope",
        busy: false,
        fieldErrors: { scenario: ["Tick at least one scenario to continue"] },
      },
    ],
    [
      "next with a selected file that has problems refuses",
      opened({ validation: invalid }),
      [{ type: "opened", commit: "4f2a", validation: invalid }, { type: "next" }],
      { busy: false, fieldErrors: { scenario: ["Fix or deselect approvals.feature to continue"] } },
    ],
    [
      "next with the problem file deselected goes to the scan",
      opened({ validation: invalid }),
      [
        { type: "opened", commit: "4f2a", validation: invalid },
        { type: "select-file", path: "approvals.feature" },
        { type: "next" },
      ],
      { busy: true, fieldErrors: {} },
    ],
    [
      "next with no name refuses",
      opened({ name: " " }),
      [{ type: "next" }],
      { busy: false, fieldErrors: { name: ["is required"] } },
    ],
    [
      "next before the project is fetched refuses",
      initialWizard("features"),
      [{ type: "next" }],
      { busy: false, fieldErrors: { scenario: ["The project is not fetched yet"] } },
    ],
    [
      "the scan moves on with the presets and fills in no value: a blank one leaves it to each scenario",
      opened({ busy: true }),
      [
        {
          type: "scanned",
          parameters: [
            {
              name: "a",
              numberOfScenarios: 1,
              schema: { type: "string" },
              value: "from values",
              default: "d",
            },
            { name: "b", numberOfScenarios: 1, schema: { type: "string" }, default: "d" },
            { name: "c", numberOfScenarios: 1, schema: { type: "string" } },
          ],
          presets,
        },
      ],
      { step: "parameters", busy: false, presets, parameters: {} },
    ],
    [
      "a typed value is not replaced by a scan",
      opened({ busy: true, parameters: { replicas: "2" } }),
      [{ type: "scanned", parameters: scanned, presets: [] }],
      { parameters: { replicas: "2" } },
    ],
    [
      "next on the parameters with a bad value stays",
      opened({ step: "parameters", scanned, parameters: { environment: "dev", replicas: "9" } }),
      [{ type: "next" }],
      { step: "parameters" },
    ],
    [
      "next on the parameters: one a preset or a default gives may stay empty, one nothing gives may not",
      opened({ step: "parameters", scanned, presets, parameters: { environment: " " } }),
      [{ type: "next" }],
      {
        step: "parameters",
        fieldErrors: {
          "parameters.replicas": ["Give replicas a value to continue. No shared value sets it."],
        },
      },
    ],
    [
      "next on the parameters: a parameter only a preset gives may stay empty",
      opened({
        step: "parameters",
        scanned: [{ name: "repositoryUrl", numberOfScenarios: 1, schema: { type: "string" } }],
        presets,
      }),
      [{ type: "next" }],
      { step: "confirm", fieldErrors: {} },
    ],
    [
      "next on the parameters moves to confirm",
      opened({ step: "parameters", scanned, parameters: { environment: "dev", replicas: "3" } }),
      [{ type: "next" }],
      { step: "confirm" },
    ],
    [
      "back from the parameters keeps the selection",
      opened({ step: "parameters", selection: { "release.feature": ["Bump"] } }),
      [{ type: "back" }],
      { step: "scope", selection: { "release.feature": ["Bump"] } },
    ],
    ["check on the scope is busy", opened(), [{ type: "check" }], { busy: true }],
    ["submit only from confirm", opened(), [{ type: "submit" }], { busy: false }],
    [
      "a rejected scope step tells its words",
      opened({ busy: true }),
      [{ type: "rejected", error: refused(["scenario", "names no scenario"]) }],
      { busy: false, formError: "names no scenario" },
    ],
    [
      "a rejected scope step that was not an API answer: not answering",
      opened({ busy: true }),
      [{ type: "rejected", error: new TypeError("Failed to fetch") }],
      { formError: "Sauron is not answering." },
    ],
    [
      "a refused name goes back to the scope",
      atConfirm(),
      [{ type: "rejected", error: refused(["name", "used by a live execution"]) }],
      { step: "scope", busy: false, fieldErrors: { name: ["used by a live execution"] } },
    ],
    [
      "a refused parameter goes back to the parameters",
      atConfirm(),
      [{ type: "rejected", error: refused(["parameters.replicas", "is above 5"]) }],
      { step: "parameters", busy: false, fieldErrors: { "parameters.replicas": ["is above 5"] } },
    ],
    [
      "the earliest step with an error wins",
      atConfirm(),
      [{ type: "rejected", error: refused(["parameters.replicas", "x"], ["name", "y"]) }],
      { step: "scope" },
    ],
    [
      "a parameter no input shows keeps it busy: the page scans again",
      atConfirm(),
      [{ type: "rejected", error: refused(["parameters.region", "is not used"]) }],
      { step: "parameters", busy: true },
    ],
    [
      "a commit that changed goes back to the scope and says to open the wizard again",
      atConfirm(),
      [{ type: "rejected", error: commitChanged }],
      {
        step: "scope",
        busy: false,
        formError:
          "The project changed after it was fetched. Open New execution again to run its latest commit.",
      },
    ],
    [
      "an invalid project carries its validation back",
      atConfirm(),
      [{ type: "rejected", error: new ApiError(400, invalidRequest) }],
      { validation: invalidRequest.validation },
    ],
    [
      "shutting down",
      atConfirm(),
      [{ type: "rejected", error: new ApiError(503, shuttingDown) }],
      { busy: false, formError: "Sauron is shutting down." },
    ],
  ])("%s", (_, state, actions, expected) => {
    // Arrange (in the row)

    // Act
    const got = run(state, actions);

    // Assert
    expect(got).toMatchObject(expected);
  });

  test.each<[string, WizardState, WizardAction]>([
    ["next while busy", opened({ busy: true }), { type: "next" }],
    ["back while busy", opened({ busy: true, step: "parameters" }), { type: "back" }],
    ["a choice while busy", opened({ busy: true }), { type: "select-all", on: false }],
    ["select an unknown file", opened(), { type: "select-file", path: "nope.feature" }],
    [
      "select the shown when they are selected",
      opened({ validation: named, selection: { "release.feature": true } }),
      { type: "select-shown", shown: [{ path: "release.feature", scenarios: ["Tag"] }] },
    ],
  ])("%s changes nothing", (_, state, action) => {
    // Arrange (in the row)

    // Act
    const got = wizardReducer(state, action);

    // Assert
    expect(got).toBe(state);
  });

  test.each<[string]>([["an input left with a bad value shows its error once it was changed"]])(
    "%s",
    () => {
      // Arrange
      const state = opened({ step: "parameters", scanned });

      // Act
      const got = run(state, [
        { type: "parameter", name: "replicas", value: "9" },
        { type: "parameter-blur", name: "replicas" },
      ]);

      // Assert
      expect(got.fieldErrors["parameters.replicas"]).toHaveLength(1);
    },
  );

  test.each<[string, Record<string, string>, Record<string, string>]>([
    ["nothing typed: no value is filled in", {}, {}],
    ["a typed value is kept as typed", { replicas: "2" }, { replicas: "2" }],
  ])("the scan fills in no value; %s", (_, typed, expected) => {
    // Arrange
    const state = opened({ busy: true, parameters: typed });

    // Act
    const got = wizardReducer(state, {
      type: "scanned",
      parameters: scanned.map((p) => ({ ...p, value: "shared" })),
      presets,
    });

    // Assert
    expect(got.parameters).toEqual(expected);
  });

  test.each<[string, Execution["presetParameters"], Record<string, string>]>([
    ["no preset: every value of the source", undefined, { environment: "dev", replicas: "3" }],
    [
      "a value a preset's scenarios read otherwise came from the preset: not resent",
      { staging: { environment: "staging", replicas: "3" } },
      { replicas: "3" },
    ],
    [
      "a value every preset's scenarios read too was given: resent",
      { staging: { environment: "dev" }, production: { replicas: "3" } },
      { environment: "dev", replicas: "3" },
    ],
  ])("a retry seeds the values its source was given; %s", (_, presetParameters, expected) => {
    // Arrange
    const given = {
      ...source,
      parameters: { environment: "dev", replicas: "3" },
      presetParameters,
    };

    // Act
    const state = initialWizard("features", given);

    // Assert
    expect(state.parameters).toEqual(expected);
  });

  test.each<[string]>([["an input left untouched shows none"]])("%s", () => {
    // Arrange
    const state = opened({ step: "parameters", scanned, parameters: { replicas: "9" } });

    // Act
    const got = wizardReducer(state, { type: "parameter-blur", name: "replicas" });

    // Assert
    expect(got).toBe(state);
  });
});

describe("TestNextLock", () => {
  // replicas has no shared value and no default; environment has a default.
  const replicas = scanned[1];
  const uncovered = (name: string) => ({ ...replicas, name }) as (typeof scanned)[number];

  test.each<[string, WizardState, string | undefined]>([
    ["the project is not opened yet: no reason to give", initialWizard("features"), undefined],
    [
      "a scope that can run",
      opened({ validation: named, selection: selectEverything(named) }),
      undefined,
    ],
    [
      "nothing selected",
      opened({ validation: named, selection: selectEverything(named, false) }),
      "Tick at least one scenario to continue",
    ],
    [
      "a selected file with problems",
      opened({ validation: invalid, selection: selectEverything(invalid) }),
      "Fix or deselect approvals.feature to continue",
    ],
    [
      "one parameter nothing gives a value",
      opened({ step: "parameters", scanned }),
      "1 parameter still needs a value",
    ],
    [
      "two of them",
      opened({ step: "parameters", scanned: [...scanned, uncovered("region")] }),
      "2 parameters still need a value",
    ],
    [
      "every parameter typed or covered",
      opened({ step: "parameters", scanned, parameters: { replicas: "3" } }),
      undefined,
    ],
    ["the confirm step never locks", opened({ step: "confirm", scanned }), undefined],
  ])("%s", (_, state, want) => {
    // Arrange (in the row)

    // Act
    const got = nextLock(state);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestFreeName", () => {
  test.each<[string, string, string[], string]>([
    ["free", "billing", ["deploy"], "billing"],
    ["taken", "billing", ["billing"], "billing 2"],
    ["taken with a gap", "billing", ["billing", "billing 3"], "billing 2"],
    ["taken twice", "billing", ["billing", "billing 2"], "billing 3"],
  ])("%s", (_, base, taken, expected) => {
    // Arrange (in the row)

    // Act
    const name = freeName(base, taken);

    // Assert
    expect(name).toBe(expected);
  });
});

describe("TestHoldsChoices", () => {
  test.each<[string, Partial<WizardState>, boolean]>([
    ["nothing chosen", {}, false],
    ["a name edited", { nameEdited: true }, true],
    ["a description", { description: "x" }, true],
    ["past the scope", { step: "parameters" }, true],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const state = { ...initialWizard("features"), ...overrides };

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
      "a name and a parameter",
      { fieldErrors: { name: ["x"], "parameters.replicas": ["y"] } },
      ["scope", "parameters"],
    ],
    [
      "a selected file with problems",
      { validation: invalid, selection: { "approvals.feature": true } },
      ["scope"],
    ],
    [
      "the same file deselected",
      { validation: invalid, selection: { "approvals.feature": [] } },
      [],
    ],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const state = { ...initialWizard("features"), ...overrides };

    // Act
    const steps = stepsWithErrors(state);

    // Assert
    expect([...steps].sort()).toEqual([...expected].sort());
  });
});

describe("TestRetryToExecutionCreate", () => {
  test("a retry given only a new name sends its source's inputs but the name and the commit", () => {
    // Arrange
    const kept = { ...source, scenario: ["release.feature:Tag"] };
    const state = run(initialWizard("features", kept), [
      { type: "taken", names: ["Release check"] },
      { type: "opened", commit: "9be0", validation: named },
      { type: "next" },
      { type: "scanned", parameters: scanned, presets: [] },
      { type: "next" },
    ]);

    // Act
    const body = toExecutionCreate(state);

    // Assert
    expect(state.step).toBe("confirm");
    expect(body).toEqual({
      name: "Release check 2",
      project: kept.project,
      commit: "9be0",
      scenario: kept.scenario,
      parameters: kept.parameters,
      maximumConcurrency: kept.maximumConcurrency,
      description: kept.description,
    });
  });
});

describe("TestRetryKeepsItsEntries", () => {
  test.each<[string, string[], WizardAction[], string[] | undefined]>([
    [
      "every scenario of a file listed one by one stays listed, in the source's order",
      ["release.feature:Tag", "release.feature:Bump"],
      [],
      ["release.feature:Tag", "release.feature:Bump"],
    ],
    [
      "a dropped entry leaves the others as the source wrote them",
      ["release.feature:Tag", "release.feature:Gone", "release.feature:Bump"],
      [],
      ["release.feature:Tag", "release.feature:Bump"],
    ],
    [
      "a changed selection is sent as the wizard writes it",
      ["release.feature:Tag", "release.feature:Bump"],
      [{ type: "select-scenario", path: "release.feature", name: "Tag" }],
      ["release.feature:Bump"],
    ],
  ])("%s", (_, entries, actions, expected) => {
    // Arrange
    const state = run(initialWizard("features", { ...source, scenario: entries }), [
      { type: "opened", commit: "9be0", validation: named },
      ...actions,
    ]);

    // Act
    const body = toExecutionCreate(state);

    // Assert
    expect(body.scenario).toEqual(expected);
  });
});

describe("TestToExecutionCreate", () => {
  test.each<[string, Partial<WizardState>, Record<string, unknown>]>([
    [
      "only the scanned parameters, the commit and the trimmed description",
      {
        commit: "4f2a",
        validation: ok,
        selection: selectEverything(ok),
        scanned,
        parameters: { replicas: "3", environment: "staging", stale: "x" },
        description: "  The release candidate  ",
        maximumConcurrency: 4,
      },
      {
        name: "features",
        project: "features",
        commit: "4f2a",
        parameters: { environment: "staging", replicas: "3" },
        description: "The release candidate",
        maximumConcurrency: 4,
      },
    ],
    [
      "a partial selection becomes scenario entries",
      {
        validation: named,
        selection: { "release.feature": ["Tag"] },
      },
      {
        name: "features",
        project: "features",
        scenario: ["release.feature:Tag"],
        maximumConcurrency: 1,
      },
    ],
    [
      "a value left empty is not sent: each scenario keeps its preset's, the shared value or the default",
      { scanned, presets, parameters: { environment: "", replicas: "3" } },
      {
        name: "features",
        project: "features",
        parameters: { replicas: "3" },
        maximumConcurrency: 1,
      },
    ],
    [
      "a local project has no commit; nothing optional adds a key",
      { parameters: { stale: "x" }, description: "  " },
      { name: "features", project: "features", maximumConcurrency: 1 },
    ],
  ])("%s", (_, overrides, expected) => {
    // Arrange
    const state = { ...initialWizard("features"), ...overrides };

    // Act
    const body = toExecutionCreate(state);

    // Assert
    expect(body).toEqual(expected as never);
  });
});

describe("TestWizardErrors", () => {
  test.each<[string]>([["unlisted parameter errors: a bare one and a name not scanned"]])(
    "%s",
    () => {
      // Arrange
      const state: WizardState = {
        ...initialWizard("features"),
        scanned,
        fieldErrors: {
          parameters: ["a"],
          "parameters.region": ["b"],
          "parameters.replicas": ["c"],
          maximumConcurrency: ["d"],
        },
      };

      // Act
      const got = unlistedParameterErrors(state);

      // Assert
      expect(got).toEqual(["a", "b"]);
    },
  );

  test.each<[string]>([
    ["errors under parameters: parameters and parameters.<name>, not parametersx"],
  ])("%s", () => {
    // Arrange
    const state: WizardState = {
      ...initialWizard("features"),
      fieldErrors: { parameters: ["a"], "parameters.x": ["b"], parametersx: ["c"] },
    };

    // Act
    const got = errorsUnder(state, "parameters");

    // Assert
    expect(got).toEqual(["a", "b"]);
  });
});
