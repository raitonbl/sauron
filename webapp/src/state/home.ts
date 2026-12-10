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

// Home's state: the projects with their counts, and the executions that ran when it loaded or were
// created since.
export interface HomeView {
  projects: readonly ProjectItem[];
  executions: ExecutionList;
  // The executions removed since the load, so that one removal is counted once.
  removed: readonly string[];
}

function changeProject(
  projects: readonly ProjectItem[],
  name: string | undefined,
  next: (p: ProjectItem) => ProjectItem,
): readonly ProjectItem[] {
  return projects.map((p) => (p.name === name ? next(p) : p));
}

export function applyHome(view: HomeView, event: EventEnvelope): HomeView {
  const executions = applyExecutionListEvent(view.executions, event);
  switch (event.eventType) {
    case "ExecutionCreateEvent": {
      const created = event.event.execution;
      // Counted only when newer than the latest one held, so a repeated event adds nothing.
      const projects = changeProject(view.projects, created.project, (p) =>
        p.latestExecution !== undefined && newestFirst(created, p.latestExecution) >= 0
          ? p
          : {
              ...p,
              latestExecution: created,
              numberOfExecutions: (p.numberOfExecutions ?? 0) + 1,
            },
      );
      return { ...view, executions, projects };
    }
    case "ExecutionStateChangeEvent": {
      const changed = event.event.execution;
      const projects = changeProject(view.projects, changed.project, (p) =>
        p.latestExecution?.id === changed.id ? { ...p, latestExecution: changed } : p,
      );
      return { ...view, executions, projects };
    }
    case "ExecutionDeleteEvent": {
      const { id, project } = event.event.execution;
      if (view.removed.includes(id)) {
        return view;
      }
      // shortcut: once its latest execution is removed, a row shows no last execution until Home
      // loads again; the event does not say which one is next.
      const projects = changeProject(view.projects, project, (p) => {
        const { latestExecution, ...rest } = p;
        return {
          ...(latestExecution?.id === id ? rest : p),
          numberOfExecutions: Math.max(0, (p.numberOfExecutions ?? 0) - 1),
        };
      });
      return { projects, executions, removed: [...view.removed, id] };
    }
    default:
      return executions === view.executions ? view : { ...view, executions };
  }
}

export function runningNow(executions: ExecutionList): ExecutionList {
  return executions.filter((e) => !isFinished(e.state));
}
