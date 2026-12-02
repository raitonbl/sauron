import { beforeAll, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { arr } from "../api/decode";
import { decodeEventEnvelope, decodeExecution } from "../api/decoders";
import { EVENT_TYPES, type EventEnvelope, type EventType, type Execution } from "../api/types";
import { applyHomeEvent, type HomeState, homeState, withTag } from "./home";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

let list: Execution[] = [];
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
  list = arr(decodeExecution)(await Bun.file(join(GOLDEN, "execution-list.json")).json());
  for (const type of EVENT_TYPES) {
    events.set(
      type,
      decodeEventEnvelope(await Bun.file(join(GOLDEN, `event/${type}.json`)).json()),
    );
  }
});

const ids = (state: HomeState): string[] => state.map((e) => e.id);

describe("TestHomeState", () => {
  test("newest creationDate first, whatever order arrives", () => {
    // Arrange
    const shuffled = [...list].reverse();

    // Act
    const got = homeState(shuffled);

    // Assert
    expect(ids(got)).toEqual(ids(list));
  });
});

describe("TestWithTag", () => {
  test.each<[string, string | undefined, number]>([
    ["no tag: every execution", undefined, 7],
    ["a tag one execution has: that one", "smoke", 1],
    ["a tag none has: none", "nightly", 0],
  ])("%s", async (_, tag, expected) => {
    // Arrange
    const tagged = decodeExecution(await Bun.file(join(GOLDEN, "execution.json")).json());
    const state = homeState([...list, { ...tagged, id: "01TAGGED" }]);

    // Act
    const got = withTag(state, tag);

    // Assert
    expect(got).toHaveLength(expected);
    expect(got.every((e) => tag === undefined || e.tags.includes(tag))).toBe(true);
  });
});

describe("TestApplyHomeEvent", () => {
  interface Row {
    name: string;
    state: () => HomeState;
    event: () => EventEnvelope;
    check: (got: HomeState, state: HomeState) => void;
  }

  test.each<Row>([
    {
      name: "create adds at the top",
      state: () => homeState(list.slice(1)),
      event: () => eventOf("ExecutionCreateEvent"),
      check: (got, state) => {
        expect(got[0]).toEqual(eventOf("ExecutionCreateEvent").event.execution);
        expect(ids(got)).toEqual([at(list, 0).id, ...ids(state)]);
      },
    },
    {
      name: "create of a known id replaces, no duplicate",
      state: () => homeState(list),
      event: () => eventOf("ExecutionCreateEvent"),
      check: (got, state) => {
        expect(ids(got)).toEqual(ids(state));
        expect(got[0]).toEqual(eventOf("ExecutionCreateEvent").event.execution);
      },
    },
    {
      name: "state change replaces",
      state: () => homeState(list),
      event: () => eventOf("ExecutionStateChangeEvent"),
      check: (got, state) => {
        expect(ids(got)).toEqual(ids(state));
        expect(got[0]).toEqual(eventOf("ExecutionStateChangeEvent").event.execution);
        expect(got.slice(1)).toEqual(state.slice(1));
      },
    },
    {
      name: "state change of an unknown id: the same array",
      state: () => homeState(list.slice(1)),
      event: () => eventOf("ExecutionStateChangeEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "count change sets only scenarioCount",
      state: () =>
        homeState(list.map((e) => ({ ...e, scenarioCount: { ...e.scenarioCount, PASSED: 0 } }))),
      event: () => eventOf("ExecutionAttributeValueChangeEvent"),
      check: (got, state) => {
        const { scenarioCount } = eventOf("ExecutionAttributeValueChangeEvent").event.execution;
        expect(got[0]).toEqual({ ...at(state, 0), scenarioCount });
        expect(got.slice(1)).toEqual(state.slice(1));
      },
    },
    {
      name: "delete removes",
      state: () => homeState(list),
      event: () => eventOf("ExecutionDeleteEvent"),
      check: (got, state) => expect(ids(got)).toEqual(ids(state).slice(0, -1)),
    },
    {
      name: "delete of an unknown id returns the same array",
      state: () => homeState(list.slice(0, -1)),
      event: () => eventOf("ExecutionDeleteEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "ScenarioStateChangeEvent returns the same array",
      state: () => homeState(list),
      event: () => eventOf("ScenarioStateChangeEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "ScenarioAttributeValueChangeEvent returns the same array",
      state: () => homeState(list),
      event: () => eventOf("ScenarioAttributeValueChangeEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
    {
      name: "StreamResetEvent returns the same array",
      state: () => homeState(list),
      event: () => eventOf("StreamResetEvent"),
      check: (got, state) => expect(got).toBe(state),
    },
  ])("$name", ({ state, event, check }) => {
    // Arrange
    const before = state();
    const envelope = event();

    // Act
    const got = applyHomeEvent(before, envelope);

    // Assert
    check(got, before);
  });

  test.each([...EVENT_TYPES])("idempotent: %s", (type) => {
    // Arrange
    const state = homeState(list);
    const event = eventOf(type);

    // Act
    const once = applyHomeEvent(state, event);
    const twice = applyHomeEvent(once, event);

    // Assert
    expect(twice).toEqual(once);
  });
});
