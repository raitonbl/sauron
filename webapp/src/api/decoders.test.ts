import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { Glob } from "bun";
import { arr, type Decoder, num, obj, opt, rec, str } from "./decode";
import {
  decodeApiErrorBody,
  decodeEntry,
  decodeEventEnvelope,
  decodeExecution,
  decodeFeature,
  decodeFetchResult,
  decodeInfo,
  decodeLogEntry,
  decodePlugin,
  decodePreset,
  decodePresetScenario,
  decodeProject,
  decodeProjectItem,
  decodeProjectParameter,
  decodeProjectType,
  decodeRepositoryTree,
  decodeScenario,
  decodeScenarioSummary,
  decodeTrace,
  decodeValidation,
  decodeVocabulary,
} from "./decoders";
import {
  type AddProject,
  ERROR_CODES,
  EVENT_TYPES,
  type ExecutionCreate,
  type PresetCreate,
  type PresetUpdate,
  type ValidateRequest,
  type Validation,
} from "./types";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

const FIXTURES: [string, Decoder<unknown>][] = [
  ["info.json", decodeInfo],
  ["configuration.json", arr(decodeEntry)],
  ["plugin.json", arr(decodePlugin)],
  ["project.json", decodeProject],
  ["project-get.json", decodeProject],
  ["project-list.json", arr(decodeProjectItem)],
  ["project-fetch.json", decodeFetchResult],
  ["repository-tree.json", decodeRepositoryTree],
  ["project-parameter-list.json", arr(decodeProjectParameter)],
  ["project-type-list.json", arr(decodeProjectType)],
  ["project-preset-scenario-list.json", arr(decodePresetScenario)],
  ["vocabulary.json", decodeVocabulary],
  ["validation-ok.json", decodeValidation],
  ["validation-invalid.json", decodeValidation],
  [
    "validation-request.json",
    obj<ValidateRequest>({ project: str, commit: opt(str), scenario: opt(arr(str)) }),
  ],
  [
    "project-add.json",
    obj<AddProject>({
      uri: str,
      ref: str,
      subPath: opt(str),
      name: str,
      description: opt(str),
      tags: opt(arr(str)),
    }),
  ],
  ["project-update.json", obj<{ ref: string }>({ ref: str })],
  ["project-value-request.json", rec<string | null>((v) => (v === null ? null : str(v)))],
  ["project-preset.json", decodePreset],
  ["project-preset-list.json", arr(decodePreset)],
  ["project-preset-create.json", obj<PresetCreate>({ name: str, values: opt(rec(str)) })],
  ["project-preset-update.json", obj<PresetUpdate>({ name: opt(str), values: opt(rec(str)) })],
  ["repository-tree-request.json", obj<{ uri: string; ref: string }>({ uri: str, ref: str })],
  [
    "execution-create.json",
    obj<ExecutionCreate>({
      name: str,
      project: str,
      commit: opt(str),
      scenario: opt(arr(str)),
      parameters: opt(rec(str)),
      preset: opt(str),
      maximumConcurrency: opt(num),
      tags: opt(arr(str)),
      description: opt(str),
    }),
  ],
  ["execution.json", decodeExecution],
  ["execution-patch.json", obj<{ state: string }>({ state: str })],
  ["execution-cancelled.json", decodeExecution],
  ["execution-list.json", arr(decodeExecution)],
  ["feature-list.json", arr(decodeFeature)],
  ["scenario-list.json", arr(decodeScenarioSummary)],
  ["scenario.json", decodeScenario],
  ["scenario-failed.json", decodeScenario],
  ["log.json", arr(decodeLogEntry)],
  ["trace.json", decodeTrace],
  ...EVENT_TYPES.map((t): [string, Decoder<unknown>] => [`event/${t}.json`, decodeEventEnvelope]),
  ...ERROR_CODES.map((c): [string, Decoder<unknown>] => [`error/${c}.json`, decodeApiErrorBody]),
];

async function fixture(file: string): Promise<unknown> {
  return Bun.file(join(GOLDEN, file)).json();
}

describe("TestFixturesDecode", () => {
  test.each(FIXTURES)("%s", async (file, decoder) => {
    // Arrange
    const json = await fixture(file);

    // Act
    const got = decoder(json, file);

    // Assert
    expect(got).toEqual(json);
  });
});

describe("TestEveryFixtureIsCovered", () => {
  test.each<[string]>([["the files on disk are the table's"]])("%s", async () => {
    // Arrange
    const onDisk = await Array.fromAsync(new Glob("**/*.json").scan({ cwd: GOLDEN }));

    // Act
    const covered = FIXTURES.map(([file]) => file);

    // Assert
    expect([...onDisk].sort()).toEqual([...covered].sort());
  });
});

describe("TestDecodeScenarioStep", () => {
  test.each<[string]>([["a failed step keeps what was expected and found"]])("%s", async () => {
    // Arrange
    const json = await fixture("scenario-failed.json");

    // Act
    const failed = decodeScenario(json).step?.find((s) => s.state === "FAILED");

    // Assert
    expect(failed).toMatchObject({ expected: "SUCCEEDED", actual: "FAILED" });
    expect(failed?.error).toBeString();
  });

  test.each([
    { name: "a non-string expected throws", field: "expected" },
    { name: "a non-string actual throws", field: "actual" },
  ])("$name", async ({ field }) => {
    // Arrange
    const json = (await fixture("scenario-failed.json")) as { step: Record<string, unknown>[] };
    json.step[3] = { ...json.step[3], [field]: 1 };

    // Act
    const act = (): unknown => decodeScenario(json);

    // Assert
    expect(act).toThrow();
  });
});

describe("TestDecodeEntry", () => {
  test.each([
    {
      name: "sensitive with a value: value dropped",
      input: { key: "a", sensitive: true, value: "s3cret" },
      want: { key: "a", sensitive: true },
    },
    {
      name: "a list value is kept",
      input: { key: "a", value: ["PATH", "HOME"] },
      want: { key: "a", value: ["PATH", "HOME"] },
    },
    { name: "no value is kept", input: { key: "a" }, want: { key: "a" } },
    { name: "a number is kept", input: { key: "a", value: 0 }, want: { key: "a", value: 0 } },
    {
      name: "a boolean is kept",
      input: { key: "a", value: false },
      want: { key: "a", value: false },
    },
  ])("$name", ({ input, want }) => {
    // Arrange (in the row)

    // Act
    const got = decodeEntry(input);

    // Assert
    expect(got).toEqual(want);
  });

  test.each([
    { name: "an object value throws", input: { key: "a", value: { b: 1 } } },
    { name: "a nested list throws", input: { key: "a", value: [["b"]] } },
    { name: "no key throws", input: { value: "b" } },
  ])("$name", ({ input }) => {
    // Arrange (in the row)

    // Act
    const act = (): unknown => decodeEntry(input);

    // Assert
    expect(act).toThrow();
  });
});

describe("TestDecodeEventEnvelope", () => {
  test.each<[string]>([["an unknown eventType throws"]])("%s", () => {
    // Arrange
    const input = { eventId: "x", eventTime: "y", eventType: "ExecutionRenameEvent", event: {} };

    // Act
    const act = (): unknown => decodeEventEnvelope(input, "event");

    // Assert
    expect(act).toThrow("event.eventType: expected one of");
  });

  test.each([...EVENT_TYPES])("%s narrows", async (eventType) => {
    // Arrange
    const json = await fixture(`event/${eventType}.json`);

    // Act
    const e = decodeEventEnvelope(json);

    // Assert
    expect(e.eventType).toBe(eventType);
    switch (e.eventType) {
      case "ExecutionCreateEvent":
      case "ExecutionStateChangeEvent":
        expect(e.event.execution.name).toBe("Release check");
        break;
      case "ExecutionAttributeValueChangeEvent":
        expect(e.event.execution.scenarioCount.RUNNING).toBeNumber();
        break;
      case "ExecutionDeleteEvent":
        expect(e.event.execution.id).toHaveLength(26);
        break;
      case "ScenarioStateChangeEvent":
        expect(e.event.feature.id).toBe(e.event.scenario.featureId);
        break;
      case "ScenarioAttributeValueChangeEvent":
        expect(e.event.scenario.finishedStepCount).toBeNumber();
        break;
      case "StreamResetEvent":
        expect(e.event).toEqual({});
        break;
    }
  });

  test.each(EVENT_TYPES.filter((t) => t.startsWith("Execution")))(
    "%s in the flat shape (the execution as the event) throws",
    async (eventType) => {
      // Arrange
      const json = (await fixture(`event/${eventType}.json`)) as {
        event: { execution: unknown };
      };
      const flat = { ...json, event: json.event.execution };

      // Act
      const act = (): unknown => decodeEventEnvelope(flat);

      // Assert
      expect(act).toThrow();
    },
  );

  test.each<[string]>([["an event that does not fit its type throws"]])("%s", () => {
    // Arrange
    const input = {
      eventId: "x",
      eventTime: "y",
      eventType: "ExecutionDeleteEvent",
      event: { execution: { id: 1 } },
    };

    // Act
    const act = (): unknown => decodeEventEnvelope(input, "event");

    // Assert
    expect(act).toThrow("event.event.execution.id: expected string");
  });
});

describe("TestDecodeExecution", () => {
  test.each([
    {
      name: "a state outside the design throws",
      change: (e: Record<string, unknown>): void => {
        e.state = "PASSED";
      },
      want: "execution.state: expected one of",
    },
    {
      name: "a scenarioCount missing CANCELLED throws",
      change: (e: Record<string, unknown>): void => {
        e.scenarioCount = { ...(e.scenarioCount as object), CANCELLED: undefined };
      },
      want: "execution.scenarioCount.CANCELLED: expected number",
    },
  ])("$name", async ({ change, want }) => {
    // Arrange
    const json = (await fixture("execution.json")) as Record<string, unknown>;
    change(json);

    // Act
    const act = (): unknown => decodeExecution(json, "execution");

    // Assert
    expect(act).toThrow(want);
  });
});

describe("TestDecodeStepProgress", () => {
  test.each([
    {
      name: "a progress without an attempt throws",
      progress: { message: "Waiting for gitlab: no workflow found yet" },
      want: "scenario.step[3].progress.attempt: expected number",
    },
    {
      name: "a progress whose message is not text throws",
      progress: { message: 7, attempt: 7 },
      want: "scenario.step[3].progress.message: expected string",
    },
  ])("$name", async ({ progress, want }) => {
    // Arrange
    const json = (await fixture("scenario.json")) as { step: Record<string, unknown>[] };
    const running = json.step[3] as Record<string, unknown>;
    running.progress = progress;

    // Act
    const act = (): unknown => decodeScenario(json, "scenario");

    // Assert
    expect(act).toThrow(want);
  });
});

describe("TestDecodeProject", () => {
  test.each([
    {
      name: "a kind outside the design",
      change: { kind: "svn" },
      want: "value.kind: expected one of",
    },
    { name: "tags that are not a list", change: { tags: "a" }, want: "value.tags: expected array" },
    { name: "no href", change: { href: undefined }, want: "value.href: expected string" },
  ])("a project with $name throws", async ({ change, want }) => {
    // Arrange
    const input = { ...((await fixture("project.json")) as object), ...change };

    // Act
    const act = (): unknown => decodeProject(input);

    // Assert
    expect(act).toThrow(want);
  });

  test.each<[string]>([["a validation keeps whether a file is selected and its scenarios"]])(
    "%s",
    () => {
      // Arrange
      const input: Validation = {
        state: "OK",
        feature: [
          {
            path: "a.feature",
            numberOfScenarios: 1,
            selected: false,
            scenario: [{ name: "A", line: 3 }],
          },
        ],
      };

      // Act
      const got = decodeValidation(input);

      // Assert
      expect(got).toEqual(input);
    },
  );
});
