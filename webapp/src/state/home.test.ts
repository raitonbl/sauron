import { beforeAll, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { arr } from "../api/decode";
import { decodeEventEnvelope, decodeExecution, decodeProjectItem } from "../api/decoders";
import {
  EVENT_TYPES,
  type EventEnvelope,
  type EventType,
  type Execution,
  type ProjectItem,
} from "../api/types";
import {
  applyExecutionListEvent,
  applyHome,
  type ExecutionList,
  type HomeView,
  runningNow,
  sortedExecutions,
} from "./home";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

// The executions of the project the event fixtures belong to, newest first, and all of them.
let list: Execution[] = [];
let all: Execution[] = [];
let projects: ProjectItem[] = [];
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

function at<T>(items: readonly T[], index: number): T {
  const item = items[index];
  if (item === undefined) {
    throw new Error(`no item at ${index}`);
  }
  return item;
}

beforeAll(async () => {
  all = arr(decodeExecution)(await Bun.file(join(GOLDEN, "execution-list.json")).json());
  list = all.filter((e) => e.project === "features");
  projects = arr(decodeProjectItem)(await Bun.file(join(GOLDEN, "project-list.json")).json());
  for (const type of EVENT_TYPES) {
    events.set(
      type,
      decodeEventEnvelope(await Bun.file(join(GOLDEN, `event/${type}.json`)).json()),
    );
  }
});

const ids = (state: ExecutionList): string[] => state.map((e) => e.id);

describe("TestSortedExecutions", () => {
  test.each<[string]>([["newest creationDate first, whatever order arrives"]])("%s", () => {
    // Arrange
    const shuffled = [...list].reverse();

    // Act
    const got = sortedExecutions(shuffled);

    // Assert
    expect(ids(got)).toEqual(ids(list));
  });
});

describe("TestRunningNow", () => {
  test.each<[string]>([["only the executions not finished"]])("%s", () => {
    // Arrange
    const state = sortedExecutions(list);

    // Act
    const got = runningNow(state);

    // Assert
    expect(got.length).toBeGreaterThan(0);
    expect(
      got.every((e) => e.state === "STARTING" || e.state === "RUNNING" || e.state === "CANCELLING"),
    ).toBe(true);
    expect(got.length).toBeLessThan(state.length);
  });
});

describe("TestApplyHome", () => {
  const view = (): HomeView => ({ projects, executions: sortedExecutions(list), removed: [] });
  const features = (v: HomeView): ProjectItem => at(v.projects, 1);
  // The fixture's execution as one created after every execution the project holds.
  const fresh = (): EventEnvelope => {
    const event = eventOf("ExecutionCreateEvent");
    const execution = {
      ...event.event.execution,
      id: "01M8GP9999NEW",
      creationDate: "2026-11-29T08:00:00Z",
    };
    return { ...event, event: { execution } };
  };
  const finished = (): EventEnvelope => {
    const event = eventOf("ExecutionStateChangeEvent");
    const execution: Execution = { ...event.event.execution, state: "FAILED" };
    return { ...event, event: { execution } };
  };
  const removalOf = (id: string): EventEnvelope => {
    const event = eventOf("ExecutionDeleteEvent");
    return { ...event, event: { execution: { id, project: "features" } } };
  };

  interface Row {
    name: string;
    event: () => EventEnvelope;
    count: number;
    latest: string | undefined;
    state?: Execution["state"];
  }

  test.each<Row>([
    {
      name: "a new execution is counted and becomes the latest",
      event: fresh,
      count: 7,
      latest: "01M8GP9999NEW",
    },
    {
      name: "the create of the latest one held is not counted again",
      event: () => eventOf("ExecutionCreateEvent"),
      count: 6,
      latest: "01M8GP3TQRW088ZJQAN1ZWNZ86",
    },
    {
      name: "a state change of the latest replaces it",
      event: finished,
      count: 6,
      latest: "01M8GP3TQRW088ZJQAN1ZWNZ86",
      state: "FAILED",
    },
    {
      name: "a removal is counted",
      event: () => eventOf("ExecutionDeleteEvent"),
      count: 5,
      latest: "01M8GP3TQRW088ZJQAN1ZWNZ86",
    },
    {
      name: "the removal of the latest leaves none",
      event: () => removalOf("01M8GP3TQRW088ZJQAN1ZWNZ86"),
      count: 5,
      latest: undefined,
    },
  ])("$name, once however often it arrives", ({ event, count, latest, state }) => {
    // Arrange
    const before = view();

    // Act
    const once = applyHome(before, event());
    const twice = applyHome(once, event());

    // Assert
    expect(features(once).numberOfExecutions).toBe(count);
    expect(features(once).latestExecution?.id).toBe(latest);
    if (state !== undefined) {
      expect(features(once).latestExecution?.state).toBe(state);
    }
    expect(twice).toEqual(once);
    expect(at(once.projects, 0)).toBe(at(before.projects, 0));
  });

  test.each<[string]>([["an event that changes nothing returns the same view"]])("%s", () => {
    // Arrange
    const before = view();

    // Act
    const got = applyHome(before, eventOf("StreamResetEvent"));

    // Assert
    expect(got).toBe(before);
  });
});

describe("TestApplyHomeEventForAProject", () => {
  test.each([
    { name: "its own create is added", project: "features", added: true },
    { name: "another project's create is not", project: "billing", added: false },
  ])("$name", ({ project, added }) => {
    // Arrange
    const state = sortedExecutions(list.slice(1));

    // Act
    const got = applyExecutionListEvent(state, eventOf("ExecutionCreateEvent"), project);

    // Assert
    expect(got === state).toBe(!added);
  });
});

describe("TestApplyHomeEvent", () => {
  interface Row {
    name: string;
    state: () => ExecutionList;
    event: () => EventEnvelope;
    check: (got: ExecutionList, state: ExecutionList) => void;
  }

  test.each<Row>([
    {
      name: "create adds at the top",
      state: () => sortedExecutions(list.slice(1)),
      event: () => eventOf("ExecutionCreateEvent"),
      check: (got, state) => {
        expect(got[0]).toEqual(eventOf("ExecutionCreateEvent").event.execution);
        expect(ids(got)).toEqual([at(list, 0).id, ...ids(state)]);
      },
    },
    {
      name: "create of a known id replaces, no duplicate",
      state: () => sortedExecutions(list),
      event: () => eventOf("ExecutionCreateEvent"),
      check: (got, state) => {
        expect(ids(got)).toEqual(ids(state));
        expect(got[0]).toEqual(eventOf("ExecutionCreateEvent").event.execution);
      },
    },
    {
      name: "state change replaces",
      state: () => sortedExecutions(list),
      event: () => eventOf("ExecutionStateChangeEvent"),
      check: (got, state) => {
        expect(ids(got)).toEqual(ids(state));
        expect(got[0]).toEqual(eventOf("ExecutionStateChangeEvent").event.execution);
        expect(got.slice(1)).toEqual(state.slice(1));
      },
    },
    {
      name: "state change of an unknown id: the same array",
      state: () => sortedExecutions(list.slice(1)),
      event: () => eventOf("ExecutionStateChangeEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "count change sets only scenarioCount",
      state: () =>
        sortedExecutions(
          list.map((e) => ({ ...e, scenarioCount: { ...e.scenarioCount, PASSED: 0 } })),
        ),
      event: () => eventOf("ExecutionAttributeValueChangeEvent"),
      check: (got, state) => {
        const { scenarioCount } = eventOf("ExecutionAttributeValueChangeEvent").event.execution;
        expect(got[0]).toEqual({ ...at(state, 0), scenarioCount });
        expect(got.slice(1)).toEqual(state.slice(1));
      },
    },
    {
      name: "delete removes",
      state: () => sortedExecutions(list),
      event: () => eventOf("ExecutionDeleteEvent"),
      check: (got, state) => expect(ids(got)).toEqual(ids(state).slice(0, -1)),
    },
    {
      name: "delete of an unknown id returns the same array",
      state: () => sortedExecutions(list.slice(0, -1)),
      event: () => eventOf("ExecutionDeleteEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "ScenarioStateChangeEvent returns the same array",
      state: () => sortedExecutions(list),
      event: () => eventOf("ScenarioStateChangeEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "ScenarioAttributeValueChangeEvent returns the same array",
      state: () => sortedExecutions(list),
      event: () => eventOf("ScenarioAttributeValueChangeEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "StreamResetEvent returns the same array",
      state: () => sortedExecutions(list),
      event: () => eventOf("StreamResetEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
  ])("$name", ({ state, event, check }) => {
    // Arrange
    const before = state();
    const envelope = event();

    // Act
    const got = applyExecutionListEvent(before, envelope);

    // Assert
    check(got, before);
  });

  test.each([...EVENT_TYPES])("idempotent: %s", (type) => {
    // Arrange
    const state = sortedExecutions(list);
    const event = eventOf(type);

    // Act
    const once = applyExecutionListEvent(state, event);
    const twice = applyExecutionListEvent(once, event);

    // Assert
    expect(twice).toEqual(once);
  });
});
