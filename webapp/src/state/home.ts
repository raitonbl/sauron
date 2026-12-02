import type { EventEnvelope, Execution, ProjectItem } from "../api/types";
import { isFinished } from "./execution";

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

// With a project, the executions of the others are not held.
export function applyHomeEvent(
  state: HomeState,
  event: EventEnvelope,
  project?: string,
): HomeState {
  switch (event.eventType) {
    case "ExecutionCreateEvent":
      if (project !== undefined && event.event.execution.project !== project) {
        return state;
      }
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

// Home's state: the projects, which the stream does not change, and the live executions.
export interface HomeView {
  projects: readonly ProjectItem[];
  executions: HomeState;
}

export function applyHome(view: HomeView, event: EventEnvelope): HomeView {
  const executions = applyHomeEvent(view.executions, event);
  return executions === view.executions ? view : { ...view, executions };
}

export function runningNow(executions: HomeState): HomeState {
  return executions.filter((e) => !isFinished(e.state));
}

export interface ProjectCard {
  // The project's newest execution, running or finished.
  latest?: Execution;
  running: number;
  kept: number;
}

// The card is read off the live executions, so it follows the stream.
export function projectCard(project: string, executions: HomeState): ProjectCard {
  const own = executions.filter((e) => e.project === project);
  const latest = own[0];
  return {
    ...(latest === undefined ? {} : { latest }),
    running: runningNow(own).length,
    kept: own.length,
  };
}
