import type {
  CurrentStep,
  EventEnvelope,
  Execution,
  ExecutionState,
  Feature,
  Scenario,
  ScenarioAttributeValueChange,
  ScenarioState,
  ScenarioStateChange,
  ScenarioSummary,
} from "../api/types";

export interface ExecutionView {
  execution: Execution;
  features: readonly Feature[];
  scenarios: readonly ScenarioSummary[];
  scenario?: Scenario;
  removed: boolean;
}

const FINISHED: ReadonlySet<ExecutionState | ScenarioState> = new Set([
  "COMPLETE",
  "PASSED",
  "FAILED",
  "ERRORED",
  "SKIPPED",
  "CANCELLED",
  "STOPPED",
]);

export function isFinished(state: ExecutionState | ScenarioState): boolean {
  return FINISHED.has(state);
}

function upsert<T extends { id: string }>(list: readonly T[], item: T): readonly T[] {
  return list.some((x) => x.id === item.id)
    ? list.map((x) => (x.id === item.id ? item : x))
    : [...list, item];
}

// currentStep is absent once no step runs, so it is set or removed, never left stale.
function withProgress<T extends ScenarioSummary>(
  item: T,
  currentStep: CurrentStep | undefined,
  finishedStepCount: number,
): T {
  const next: T = { ...item, finishedStepCount };
  if (currentStep === undefined) {
    delete next.currentStep;
  } else {
    next.currentStep = currentStep;
  }
  return next;
}

function applyScenarioState(view: ExecutionView, change: ScenarioStateChange): ExecutionView {
  const { scenario, feature, executionCount } = change;
  const next: ExecutionView = {
    ...view,
    execution: { ...view.execution, scenarioCount: executionCount },
    features: upsert(view.features, feature),
    scenarios: upsert(view.scenarios, scenario),
  };
  if (view.scenario?.id === scenario.id) {
    const { step, engine } = view.scenario;
    next.scenario = {
      ...scenario,
      ...(step === undefined ? {} : { step }),
      ...(engine === undefined ? {} : { engine }),
    };
  }
  return next;
}

function applyScenarioAttribute(
  view: ExecutionView,
  change: ScenarioAttributeValueChange,
): ExecutionView {
  const { id, currentStep, finishedStepCount } = change.scenario;
  const next: ExecutionView = {
    ...view,
    scenarios: view.scenarios.map((s) =>
      s.id === id ? withProgress(s, currentStep, finishedStepCount) : s,
    ),
  };
  if (view.scenario?.id === id) {
    const scenario = withProgress(view.scenario, currentStep, finishedStepCount);
    const { step, engine } = change;
    if (step !== undefined && scenario.step !== undefined) {
      scenario.step = scenario.step.map((s) => (s.index === step.index ? step : s));
    }
    if (engine !== undefined) {
      scenario.engine = engine;
    }
    next.scenario = scenario;
  }
  return next;
}

export function applyExecutionEvent(view: ExecutionView, event: EventEnvelope): ExecutionView {
  const id = view.execution.id;
  switch (event.eventType) {
    case "ExecutionStateChangeEvent":
      return event.event.execution.id === id ? { ...view, execution: event.event.execution } : view;
    case "ExecutionAttributeValueChangeEvent":
      return event.event.execution.id === id
        ? {
            ...view,
            execution: { ...view.execution, scenarioCount: event.event.execution.scenarioCount },
          }
        : view;
    case "ExecutionDeleteEvent":
      return event.event.execution.id === id ? { ...view, removed: true } : view;
    case "ScenarioStateChangeEvent":
      return event.event.executionId === id ? applyScenarioState(view, event.event) : view;
    case "ScenarioAttributeValueChangeEvent":
      return event.event.executionId === id ? applyScenarioAttribute(view, event.event) : view;
    default:
      return view;
  }
}
