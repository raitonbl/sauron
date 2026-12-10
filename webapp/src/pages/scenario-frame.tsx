import type { JSX, ReactNode } from "react";
import type { Scenario } from "../api/types";
import { Breadcrumb } from "../components/breadcrumb";
import { ConnectionBanner } from "../components/connection-banner";
import type { ScenarioLive } from "../hooks/use-scenario";
import { displayName, featureName } from "../lib/execution";
import type { Route } from "../lib/route";
import type { ExecutionView } from "../state/execution";
import { ExecutionRemoved } from "./execution-removed";

interface ScenarioFrameProps {
  live: ScenarioLive;
  executionId: string;
  // The scenario's sub-page, drawn as the breadcrumb's last item.
  page?: "Logs" | "Traces";
  render: (scenario: Scenario, view: ExecutionView) => ReactNode;
}

function trail(
  view: ExecutionView,
  scenario: Scenario,
  executionId: string,
  page: string | undefined,
): { label: string; to?: Route }[] {
  const feature = view.features.find((f) => f.id === scenario.featureId);
  const featureRoute: Route | undefined =
    feature === undefined ? undefined : { page: "feature", executionId, featureId: feature.id };
  const scenarioRoute: Route = { page: "scenario", executionId, scenarioId: scenario.id };
  return [
    { label: "Home", to: { page: "home" } },
    {
      label: view.execution.project,
      to: { page: "project", name: view.execution.project, tab: "executions" },
    },
    { label: displayName(view.execution), to: { page: "execution", executionId } },
    ...(feature === undefined ? [] : [{ label: featureName(feature), to: featureRoute }]),
    page === undefined ? { label: scenario.name } : { label: scenario.name, to: scenarioRoute },
    ...(page === undefined ? [] : [{ label: page }]),
  ];
}

export function ScenarioFrame({
  live,
  executionId,
  page,
  render,
}: ScenarioFrameProps): JSX.Element {
  const { view, scenario } = live;
  if (view?.removed === true) {
    return <ExecutionRemoved project={view.execution.project} />;
  }
  return (
    <div className="page">
      <ConnectionBanner
        live={live.live}
        missing="This scenario or its execution no longer exists."
      />
      {view !== undefined && scenario !== undefined && (
        <>
          <Breadcrumb items={trail(view, scenario, executionId, page)} />
          {render(scenario, view)}
        </>
      )}
    </div>
  );
}
