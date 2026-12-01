import type { EventEnvelope, Execution } from "../api/types";

export type HomeState = readonly Execution[];

function newestFirst(a: Execution, b: Execution): number {
  if (a.creationDate === b.creationDate) {
    return a.id < b.id ? 1 : a.id > b.id ? -1 : 0;
  }
  return a.creationDate < b.creationDate ? 1 : -1;
}

export function homeState(executions: readonly Execution[]): HomeState {
  return [...executions].sort(newestFirst);
}

function replace(state: HomeState, id: string, next: (e: Execution) => Execution): HomeState {
  if (!state.some((e) => e.id === id)) {
    return state;
  }
  return state.map((e) => (e.id === id ? next(e) : e));
}

export function applyHomeEvent(state: HomeState, event: EventEnvelope): HomeState {
  switch (event.eventType) {
    case "ExecutionCreateEvent":
      return homeState([
        ...state.filter((e) => e.id !== event.event.execution.id),
        event.event.execution,
      ]);
    case "ExecutionStateChangeEvent":
      return replace(state, event.event.execution.id, () => event.event.execution);
    case "ExecutionAttributeValueChangeEvent":
      return replace(state, event.event.execution.id, (e) => ({
        ...e,
        scenarioCount: event.event.execution.scenarioCount,
      }));
    case "ExecutionDeleteEvent":
      return state.some((e) => e.id === event.event.execution.id)
        ? state.filter((e) => e.id !== event.event.execution.id)
        : state;
    default:
      return state;
  }
}

// The executions Home shows: all of them, or those with the tag the address names.
export function withTag(state: HomeState, tag: string | undefined): HomeState {
  return tag === undefined ? state : state.filter((e) => e.tags.includes(tag));
}
