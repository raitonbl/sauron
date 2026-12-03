import { beforeAll, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { arr } from "../api/decode";
import { decodeEventEnvelope, decodeExecution } from "../api/decoders";
import { EVENT_TYPES, type EventEnvelope, type EventType, type Execution } from "../api/types";
import {
  applyExecutionListEvent,
  applyHome,
  type ExecutionList,
  projectCard,
  runningNow,
  sortedExecutions,
} from "./home";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

// The executions of the project the event fixtures belong to, newest first, and all of them.
let list: Execution[] = [];
let all: Execution[] = [];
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

describe("TestProjectCard", () => {
  test.each<[string]>([
    ["the newest execution of the project, how many run and how many are kept"],
  ])("%s", () => {
    // Arrange
    const state = sortedExecutions(list);

    // Act
    const got = projectCard("features", state);

    // Assert
    expect(got.latest?.id).toBe(at(state, 0).id);
    expect(got.kept).toBe(state.length);
    expect(got.running).toBe(runningNow(state).length);
  });

  test.each<[string]>([["another project's card counts only its own executions"]])("%s", () => {
    // Arrange
    const state = sortedExecutions(all);

    // Act
    const got = projectCard("ci", state);

    // Assert
    expect(got).toEqual({ latest: at(all, 0), running: 1, kept: 1 });
  });

  test.each<[string]>([["a project with no execution"]])("%s", () => {
    // Arrange
    const state = sortedExecutions(list);

    // Act
    const got = projectCard("nobody", state);

    // Assert
    expect(got).toEqual({ running: 0, kept: 0 });
  });
});

describe("TestApplyHome", () => {
  test.each<[string]>([["an event changes the executions and keeps the projects"]])("%s", () => {
    // Arrange
    const view = { projects: [], executions: sortedExecutions(list.slice(1)) };

    // Act
    const got = applyHome(view, eventOf("ExecutionCreateEvent"));

    // Assert
    expect(got.projects).toBe(view.projects);
    expect(got.executions[0]).toEqual(eventOf("ExecutionCreateEvent").event.execution);
  });

  test.each<[string]>([["an event that changes nothing returns the same view"]])("%s", () => {
    // Arrange
    const view = { projects: [], executions: sortedExecutions(list) };

    // Act
    const got = applyHome(view, eventOf("StreamResetEvent"));

    // Assert
    expect(got).toBe(view);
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
