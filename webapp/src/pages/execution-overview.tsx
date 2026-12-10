import type { JSX } from "react";
import { Breadcrumb } from "../components/breadcrumb";
import { Button } from "../components/button";
import { Counters } from "../components/counters";
import { CountsBar } from "../components/counts-bar";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import {
  displayName,
  executionActions,
  executionElapsed,
  featureName,
  liveHeading,
  selectionText,
  sourceText,
  totalOf,
} from "../lib/execution";
import { clock, countsLabel } from "../lib/format";
import { type ExecutionView, isFinished } from "../state/execution";
import { ExecutionError } from "./execution-error";
import { FeatureCard } from "./feature-card";
import { RunningCard } from "./running-card";

interface ExecutionOverviewProps {
  view: ExecutionView;
  now: number;
  onStop: () => void;
  onReport: () => void;
  onRemove: () => void;
}

// The squares' colours, by what they tell: a skipped or cancelled scenario was not run.
const LEGEND = [
  ["passed", "Passed"],
  ["failed", "Failed"],
  ["running", "Running"],
  ["pending", "Not run"],
] as const;

export function ExecutionOverview({
  view,
  now,
  onStop,
  onReport,
  onRemove,
}: ExecutionOverviewProps): JSX.Element {
  const { execution, features, scenarios } = view;
  const count = execution.scenarioCount;
  const finished = isFinished(execution.state);
  const cancelling = execution.state === "CANCELLING";
  const actions = executionActions(execution.state);
  const heading = liveHeading(execution);
  const source = sourceText(execution);
  const name = displayName(execution);
  const running = scenarios.filter((s) => s.state === "RUNNING");
  const names = new Map(features.map((f) => [f.id, featureName(f)]));
  return (
    <>
      <Breadcrumb
        items={[
          { label: "Home", to: { page: "home" } },
          {
            label: execution.project,
            to: { page: "project", name: execution.project, tab: "executions" },
          },
          { label: name },
        ]}
      />
      <section className="live-hero">
        <div className="live-hero-text">
          <p className="live-status">
            {finished || cancelling ? (
              <StateBadge state={execution.state} />
            ) : (
              <span className="live-mark">
                <span aria-hidden="true" className="live-dot" />
                LIVE
              </span>
            )}
            <span className="live-clock">{clock(executionElapsed(execution, now), "hms")}</span>
          </p>
          <h1 className="hero-title">{heading.title}</h1>
          <p className="live-lead">{heading.line}</p>
          {execution.description !== undefined && (
            <p className="execution-description">{execution.description}</p>
          )}
          <p className="live-meta">
            {source !== undefined && (
              <span className="live-ref">
                <Icon name="branch" size={14} />
                {source}
              </span>
            )}
            <span>{selectionText(execution)}</span>
          </p>
          <div className="live-actions">
            {finished ? (
              <Button icon="logs" onClick={onReport}>
                Report
              </Button>
            ) : (
              <Button
                icon="logs"
                title="Available when the execution finishes"
                locked="The report can be opened when the execution finishes."
              >
                Report
              </Button>
            )}
            {actions.includes("retry") && (
              <Link
                to={{ page: "run", name: execution.project, from: execution.id }}
                ariaLabel={`Retry: open New execution with the scenarios, parameter values and concurrency of ${execution.name}`}
                className="button button-primary"
              >
                <Icon name="retry" size={15} />
                Retry
              </Link>
            )}
            {actions.includes("stop") && (
              <Button variant="destructive" icon="stop" onClick={onStop}>
                Stop
              </Button>
            )}
            {cancelling && (
              <button type="button" className="button button-locked" aria-disabled="true">
                <Icon name="stop" size={15} />
                Stopping
              </button>
            )}
            {actions.includes("remove") && (
              <Button
                variant="destructive"
                icon="trash"
                aria-label={`Remove ${name}`}
                onClick={onRemove}
              >
                Remove
              </Button>
            )}
          </div>
        </div>
        {execution.state === "ERRORED" ? (
          <ExecutionError execution={execution} />
        ) : (
          <Counters count={count} label="Scenario counts" />
        )}
      </section>
      {totalOf(count) > 0 && <CountsBar count={count} label={`Progress: ${countsLabel(count)}`} />}
      {running.length > 0 && (
        <section className="live-section" aria-labelledby="live-running-title">
          <h2 id="live-running-title" className="section-title">
            Running now
          </h2>
          <div className="card-grid">
            {running.map((s) => (
              <RunningCard
                key={s.id}
                executionId={execution.id}
                scenario={s}
                featureName={names.get(s.featureId) ?? ""}
                now={now}
              />
            ))}
          </div>
        </section>
      )}
      {features.length > 0 && (
        <section className="live-section" aria-labelledby="live-features-title">
          <div className="live-section-head">
            <h2 id="live-features-title" className="section-title">
              Features
            </h2>
            <p className="squares-legend">
              <span>One square is one scenario</span>
              {LEGEND.map(([state, word]) => (
                <span key={state} className="squares-legend-item">
                  <span aria-hidden="true" className={`square square-${state}`} />
                  {word}
                </span>
              ))}
            </p>
          </div>
          <div className="card-grid">
            {features.map((f) => (
              <FeatureCard
                key={f.id}
                executionId={execution.id}
                feature={f}
                scenarios={scenarios.filter((s) => s.featureId === f.id)}
                now={now}
              />
            ))}
          </div>
        </section>
      )}
    </>
  );
}
