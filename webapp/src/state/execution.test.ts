import { beforeAll, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { arr } from "../api/decode";
import {
  decodeEventEnvelope,
  decodeExecution,
  decodeFeature,
  decodeScenario,
  decodeScenarioSummary,
} from "../api/decoders";
import {
  EVENT_TYPES,
  type EventEnvelope,
  type EventType,
  type Execution,
  type ExecutionState,
  type Feature,
  type Scenario,
  type ScenarioState,
  type ScenarioSummary,
} from "../api/types";
import { applyExecutionEvent, type ExecutionView, isFinished } from "./execution";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

let execution: Execution;
let features: Feature[] = [];
let scenarios: ScenarioSummary[] = [];
let scenario: Scenario;
const events = new Map<EventType, EventEnvelope>();

type Of<T extends EventType> = Extract<EventEnvelope, { eventType: T }>;

function isType<T extends EventType>(event: EventEnvelope, type: T): event is Of<T> {
  return event.eventType === type;
}

function eventOf<T extends EventType>(type: T): Of<T> {
  const event = events.get(type);
  if (event === undefined || !isType(event, type)) {
    throw new Error(`no fixture for ${type}`);
  }
  return event;
}

function byId<T extends { id: string }>(items: readonly T[], id: string): T {
  const item = items.find((x) => x.id === id);
  if (item === undefined) {
    throw new Error(`no item ${id}`);
  }
  return item;
}

const json = async (file: string): Promise<unknown> => Bun.file(join(GOLDEN, file)).json();

beforeAll(async () => {
  execution = decodeExecution(await json("execution.json"));
  features = arr(decodeFeature)(await json("feature-list.json"));
  scenarios = arr(decodeScenarioSummary)(await json("scenario-list.json"));
  scenario = decodeScenario(await json("scenario.json"));
  for (const type of EVENT_TYPES) {
    events.set(type, decodeEventEnvelope(await json(`event/${type}.json`)));
  }
});

const baseView = (): ExecutionView => ({ execution, features, scenarios, removed: false });

describe("TestApplyExecutionEvent", () => {
  interface Row {
    name: string;
    view: () => ExecutionView;
    event: () => EventEnvelope;
    check: (got: ExecutionView, view: ExecutionView) => void;
  }

  test.each<Row>([
    {
      name: "scenario PENDING to RUNNING: list item, counts and feature are the event's",
      view: () => {
        const { scenario: s, feature: f } = eventOf("ScenarioStateChangeEvent").event;
        return {
          ...baseView(),
          scenarios: scenarios.map((x) =>
            x.id === s.id
              ? { ...x, state: "PENDING", finishedStepCount: 0, currentStep: undefined }
              : x,
          ),
          features: features.map((x) =>
            x.id === f.id ? { ...x, state: "PENDING", startDate: undefined } : x,
          ),
        };
      },
      event: () => eventOf("ScenarioStateChangeEvent"),
      check: (got, view) => {
        const {
          scenario: s,
          feature: f,
          executionCount,
        } = eventOf("ScenarioStateChangeEvent").event;
        expect(byId(got.scenarios, s.id)).toEqual(s);
        expect(got.scenarios.map((x) => x.id)).toEqual(view.scenarios.map((x) => x.id));
        expect(got.execution).toEqual({ ...view.execution, scenarioCount: executionCount });
        expect(byId(got.features, f.id)).toEqual(f);
        expect(got.features.filter((x) => x.id !== f.id)).toEqual(
          view.features.filter((x) => x.id !== f.id),
        );
      },
    },
    {
      name: "a feature and a scenario the view does not hold are appended",
      view: () => ({ ...baseView(), features: [], scenarios: [] }),
      event: () => eventOf("ScenarioStateChangeEvent"),
      check: (got) => {
        const { scenario: s, feature: f } = eventOf("ScenarioStateChangeEvent").event;
        expect(got.scenarios).toEqual([s]);
        expect(got.features).toEqual([f]);
      },
    },
    {
      name: "the feature's state is the event's even when its counts would rank otherwise",
      view: baseView,
      event: () => {
        const e = eventOf("ScenarioStateChangeEvent");
        const scenarioCount = {
          ...e.event.feature.scenarioCount,
          RUNNING: 0,
          FAILED: 0,
          PENDING: 1,
          PASSED: 3,
        };
        return {
          ...e,
          event: { ...e.event, feature: { ...e.event.feature, state: "RUNNING", scenarioCount } },
        };
      },
      check: (got) => {
        const f = byId(got.features, eventOf("ScenarioStateChangeEvent").event.feature.id);
        expect(f.state).toBe("RUNNING");
        expect(f.scenarioCount.PASSED).toBe(3);
        expect(f.scenarioCount.PENDING).toBe(1);
      },
    },
    {
      name: "scenario state change on the open scenario: summary spread, step and engine stay",
      view: () => ({ ...baseView(), scenario }),
      event: () => {
        const e = eventOf("ScenarioStateChangeEvent");
        const { currentStep: _, ...finished } = e.event.scenario;
        return {
          ...e,
          event: { ...e.event, scenario: { ...finished, state: "PASSED", finishedStepCount: 5 } },
        };
      },
      check: (got) => {
        expect(got.scenario?.state).toBe("PASSED");
        expect(got.scenario?.finishedStepCount).toBe(5);
        expect(got.scenario).not.toHaveProperty("currentStep");
        expect(got.scenario?.step).toEqual(scenario.step);
        expect(got.scenario?.engine).toEqual(scenario.engine);
      },
    },
    {
      name: "step event replaces scenario.step[3] only and leaves scenarios[] step-free",
      view: () => {
        const step = (scenario.step ?? []).map((s) =>
          s.index === 3 ? { index: 3, keyword: s.keyword, text: s.text } : s,
        );
        return {
          ...baseView(),
          scenarios: scenarios.map((x) =>
            x.id === scenario.id ? { ...x, finishedStepCount: 2, currentStep: undefined } : x,
          ),
          scenario: { ...scenario, step, finishedStepCount: 2 },
        };
      },
      event: () => eventOf("ScenarioAttributeValueChangeEvent"),
      check: (got, view) => {
        const e = eventOf("ScenarioAttributeValueChangeEvent").event;
        const want = (view.scenario?.step ?? []).map((s) => (s.index === 3 ? (e.step ?? s) : s));
        expect(e.step?.index).toBe(3);
        expect(got.scenario?.step).toEqual(want);
        expect(got.scenario?.currentStep).toEqual(e.scenario.currentStep);
        expect(got.scenario?.finishedStepCount).toBe(3);
        const item = byId(got.scenarios, e.scenario.id);
        expect(item.currentStep).toEqual(e.scenario.currentStep);
        expect(item.finishedStepCount).toBe(3);
        for (const x of got.scenarios) {
          expect(x).not.toHaveProperty("step");
          expect(x).not.toHaveProperty("engine");
        }
      },
    },
    {
      name: "engine replaces the engine activity",
      view: () => ({ ...baseView(), scenario: { ...scenario, engine: { branch: "old" } } }),
      event: () => eventOf("ScenarioAttributeValueChangeEvent"),
      check: (got) =>
        expect(got.scenario?.engine).toEqual(
          eventOf("ScenarioAttributeValueChangeEvent").event.engine,
        ),
    },
    {
      name: "a step event without currentStep removes it",
      view: () => ({ ...baseView(), scenario }),
      event: () => {
        const e = eventOf("ScenarioAttributeValueChangeEvent");
        return {
          ...e,
          event: { ...e.event, scenario: { id: e.event.scenario.id, finishedStepCount: 5 } },
        };
      },
      check: (got) => {
        expect(got.scenario).not.toHaveProperty("currentStep");
        expect(byId(got.scenarios, scenario.id)).not.toHaveProperty("currentStep");
      },
    },
    {
      name: "execution state change replaces the execution",
      view: () => ({ ...baseView(), execution: { ...execution, state: "STARTING" } }),
      event: () => eventOf("ExecutionStateChangeEvent"),
      check: (got) =>
        expect(got.execution).toEqual(eventOf("ExecutionStateChangeEvent").event.execution),
    },
    {
      name: "delete sets removed",
      view: () => ({
        ...baseView(),
        execution: { ...execution, id: eventOf("ExecutionDeleteEvent").event.execution.id },
      }),
      event: () => eventOf("ExecutionDeleteEvent"),
      check: (got, view) => expect(got).toEqual({ ...view, removed: true }),
    },
  ])("$name", ({ view, event, check }) => {
    // Arrange
    const before = view();
    const envelope = event();

    // Act
    const got = applyExecutionEvent(before, envelope);

    // Assert
    check(got, before);
  });

  test.each([...EVENT_TYPES])("another execution's %s returns the same view", (type) => {
    // Arrange
    const view: ExecutionView = {
      ...baseView(),
      execution: { ...execution, id: "01M8ZZZZZZZZZZZZZZZZZZZZZZ" },
      scenario,
    };

    // Act
    const got = applyExecutionEvent(view, eventOf(type));

    // Assert
    expect(got).toBe(view);
  });

  test.each([...EVENT_TYPES])("idempotent: %s", (type) => {
    // Arrange
    const view: ExecutionView = { ...baseView(), scenario };
    const event = eventOf(type);

    // Act
    const once = applyExecutionEvent(view, event);
    const twice = applyExecutionEvent(once, event);

    // Assert
    expect(twice).toEqual(once);
  });
});

describe("TestIsFinished", () => {
  test.each<{ state: ExecutionState | ScenarioState; want: boolean }>([
    { state: "COMPLETE", want: true },
    { state: "PASSED", want: true },
    { state: "FAILED", want: true },
    { state: "ERRORED", want: true },
    { state: "SKIPPED", want: true },
    { state: "CANCELLED", want: true },
    { state: "STOPPED", want: true },
    { state: "STARTING", want: false },
    { state: "RUNNING", want: false },
    { state: "CANCELLING", want: false },
    { state: "PENDING", want: false },
  ])("$state", ({ state, want }) => {
    // Arrange (in the row)

    // Act
    const got = isFinished(state);

    // Assert
    expect(got).toBe(want);
  });
});
