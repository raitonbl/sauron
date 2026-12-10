import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { stateOf } from "../api/stream";
import type { ExecutionState } from "../api/types";
import { Breadcrumb } from "../components/breadcrumb";
import { Chip } from "../components/chip";
import { ConnectionBanner } from "../components/connection-banner";
import { CountChips } from "../components/count-chips";
import { EmptyState } from "../components/empty-state";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { StateBadge } from "../components/state-badge";
import { useExecution } from "../hooks/use-execution";
import { useNow } from "../hooks/use-now";
import { displayName, featureName } from "../lib/execution";
import { countsLabel, elapsedClock } from "../lib/format";
import { filterChips, filterScenarios, PRESET_TAG, type ScenarioFilter } from "../lib/scenario";
import { isFinished } from "../state/execution";
import { ExecutionRemoved } from "./execution-removed";
import { NotFound } from "./not-found";
import { ScenarioRow } from "./scenario-row";
import { ScenarioSquares } from "./scenario-squares";

interface FeaturePageProps {
  client: ApiClient;
  executionId: string;
  featureId: string;
}

const runs = (state: ExecutionState | undefined): boolean =>
  state !== undefined && !isFinished(state);

export function FeaturePage({ client, executionId, featureId }: FeaturePageProps): JSX.Element {
  const live = useExecution(client, executionId);
  const view = stateOf(live);
  const now = useNow(live.status === "live" && runs(view?.execution.state));
  const [filter, setFilter] = useState<ScenarioFilter>("ALL");
  const [query, setQuery] = useState("");

  if (view?.removed === true) {
    return <ExecutionRemoved project={view.execution.project} />;
  }
  if (view === undefined) {
    return (
      <div className="page">
        <ConnectionBanner live={live} />
      </div>
    );
  }
  const feature = view.features.find((f) => f.id === featureId);
  if (feature === undefined) {
    return <NotFound />;
  }
  const scenarios = view.scenarios.filter((s) => s.featureId === feature.id);
  const rows = filterScenarios(scenarios, filter, query);
  const took = elapsedClock(feature.startDate, feature.completionDate, now);
  const { preset } = feature;
  return (
    <div className="page">
      <ConnectionBanner live={live} />
      <Breadcrumb
        items={[
          { label: "Home", to: { page: "home" } },
          {
            label: view.execution.project,
            to: { page: "project", name: view.execution.project, tab: "executions" },
          },
          { label: displayName(view.execution), to: { page: "execution", executionId } },
          { label: featureName(feature) },
        ]}
      />
      <section className="feature-hero">
        <div className="feature-hero-title">
          <h1 className="page-title page-title-m">{featureName(feature)}</h1>
          <StateBadge state={feature.state} />
        </div>
        {feature.description !== undefined && <p className="page-lead">{feature.description}</p>}
        <p className="feature-path">{feature.path}</p>
        {preset !== undefined && (
          <p className="feature-preset">
            <span className="feature-preset-label">Feature preset</span>
            <span className="preset-chip">
              <Icon name="sliders" size={14} />
              preset: {preset}
            </span>
            <span className="pill">
              {PRESET_TAG}
              {preset}
            </span>
          </p>
        )}
        <div className="feature-hero-facts">
          <ScenarioSquares
            scenarios={scenarios}
            label={`Scenarios: ${countsLabel(feature.scenarioCount)}`}
            className="squares-l"
          />
          <CountChips count={feature.scenarioCount} label="Scenario counts" />
          <span className="feature-clock">{took}</span>
        </div>
      </section>
      <section className="live-section" aria-labelledby="feature-scenarios-title">
        <h2 id="feature-scenarios-title" className="visually-hidden">
          Scenarios
        </h2>
        <div className="feature-filters">
          <div className="chips">
            {filterChips(scenarios).map((chip) => (
              <Chip
                key={chip.filter}
                label={chip.label}
                count={chip.count}
                pressed={chip.filter === filter}
                onPress={() => setFilter(chip.filter)}
              />
            ))}
          </div>
          <FilterInput
            label="Filter by name or tag"
            value={query}
            onChange={setQuery}
            placeholder="deploy, @smoke"
          />
        </div>
        <ul className="scenario-rows" aria-labelledby="feature-scenarios-title">
          {rows.map((s) => (
            <ScenarioRow
              key={s.id}
              executionId={executionId}
              scenario={s}
              featurePreset={preset}
              now={now}
            />
          ))}
        </ul>
        {rows.length === 0 && (
          <EmptyState icon="search" title="No scenario matches">
            Choose another state or clear the filter.
          </EmptyState>
        )}
      </section>
    </div>
  );
}
