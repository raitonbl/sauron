import type { EventEnvelope, Execution, ProjectItem } from "../api/types";
import { isFinished } from "./execution";

export type ExecutionList = readonly Execution[];

function newestFirst(a: Execution, b: Execution): number {
  if (a.creationDate === b.creationDate) {
    return a.id < b.id ? 1 : a.id > b.id ? -1 : 0;
  }
  return a.creationDate < b.creationDate ? 1 : -1;
}

export function sortedExecutions(executions: readonly Execution[]): ExecutionList {
  return [...executions].sort(newestFirst);
}

function replace(
  state: ExecutionList,
  id: string,
  next: (e: Execution) => Execution,
): ExecutionList {
  if (!state.some((e) => e.id === id)) {
    return state;
  }
  return state.map((e) => (e.id === id ? next(e) : e));
}

// With a project, the executions of the others are not held.
export function applyExecutionListEvent(
  state: ExecutionList,
  event: EventEnvelope,
  project?: string,
): ExecutionList {
  switch (event.eventType) {
    case "ExecutionCreateEvent":
      if (project !== undefined && event.event.execution.project !== project) {
        return state;
      }
      return sortedExecutions([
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
  executions: ExecutionList;
}

export function applyHome(view: HomeView, event: EventEnvelope): HomeView {
  const executions = applyExecutionListEvent(view.executions, event);
  return executions === view.executions ? view : { ...view, executions };
}

export function runningNow(executions: ExecutionList): ExecutionList {
  return executions.filter((e) => !isFinished(e.state));
}

export interface ProjectCard {
  // The project's newest execution, running or finished.
  latest?: Execution;
  running: number;
  kept: number;
}

// The card is read off the live executions, so it follows the stream.
export function projectCard(project: string, executions: ExecutionList): ProjectCard {
  const own = executions.filter((e) => e.project === project);
  const latest = own[0];
  return {
    ...(latest === undefined ? {} : { latest }),
    running: runningNow(own).length,
    kept: own.length,
  };
}
