import type { JSX } from "react";
import { Breadcrumb } from "../components/breadcrumb";
import { CountsBar } from "../components/counts-bar";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { Logo } from "../components/logo";
import { StateBadge } from "../components/state-badge";
import { TagList } from "../components/tag-list";
import {
  displayName,
  executionActions,
  featureName,
  LIVE_COUNTERS,
  liveHeading,
} from "../lib/execution";
import { clock, countsLabel, elapsed } from "../lib/format";
import { type ExecutionView, isFinished } from "../state/execution";
import { FeatureCard } from "./feature-card";
import { RunningCard } from "./running-card";

interface ExecutionOverviewProps {
  view: ExecutionView;
  now: number;
  onStop: () => void;
  onReport: () => void;
}

export function ExecutionOverview({
  view,
  now,
  onStop,
  onReport,
}: ExecutionOverviewProps): JSX.Element {
  const { execution, features, scenarios } = view;
  const count = execution.scenarioCount;
  const finished = isFinished(execution.state);
  const heading = liveHeading(execution);
  const time = clock(elapsed(execution.startDate, execution.completionDate, now) ?? 0, "hms");
  const running = scenarios.filter((s) => s.state === "RUNNING");
  const names = new Map(features.map((f) => [f.id, featureName(f)]));
  return (
    <>
      <Breadcrumb
        items={[{ label: "Home", to: { page: "home" } }, { label: displayName(execution) }]}
      />
      <section className="live-hero">
        <Logo
          size={132}
          className="home-logo"
          alt="Sauron icon: a molten-gold eye inside a circuit ring"
        />
        <div className="home-hero-text">
          <p className="live-status">
            {finished ? (
              <StateBadge state={execution.state} />
            ) : (
              <span className="live-mark">
                <span aria-hidden="true" className="live-dot" />
                LIVE
              </span>
            )}
            <span className="live-clock">{time}</span>
          </p>
          <h1 className="page-title">{heading.title}</h1>
          <p className="home-lead">{heading.line}</p>
          {execution.description !== undefined && (
            <p className="execution-description live-description">{execution.description}</p>
          )}
          <TagList tags={execution.tags} />
          <div className="live-actions">
            {finished && (
              <button type="button" className="button" onClick={onReport}>
                <Icon name="logs" />
                Report
              </button>
            )}
            {executionActions(execution.state).includes("retry") && (
              <Link
                to={{ page: "run", name: execution.project, from: execution.id }}
                ariaLabel={`Retry: open New execution with the scenarios, parameter values and concurrency of ${execution.name}`}
                className="button button-primary"
              >
                <Icon name="retry" />
                Retry
              </Link>
            )}
            {executionActions(execution.state).includes("stop") && (
              <button type="button" className="button button-danger" onClick={onStop}>
                <Icon name="stop" />
                Stop
              </button>
            )}
          </div>
        </div>
        <dl className="live-counters" aria-label="Scenario counts">
          {LIVE_COUNTERS.map((state) => (
            <div key={state} className="live-counter">
              <dt className="live-counter-label">{state}</dt>
              <dd className={`live-counter-value live-counter-${state.toLowerCase()}`}>
                {count[state]}
              </dd>
            </div>
          ))}
        </dl>
      </section>
      <CountsBar count={count} label={`Progress: ${countsLabel(count)}`} />
      {running.length > 0 && (
        <section className="live-section" aria-labelledby="live-running-title">
          <h2 id="live-running-title" className="home-section-title">
            Running now
          </h2>
          <div className="execution-grid">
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
      <section className="live-section" aria-labelledby="live-features-title">
        <div className="live-section-head">
          <h2 id="live-features-title" className="home-section-title">
            Features
          </h2>
          <p className="muted">One square is one scenario</p>
        </div>
        <div className="execution-grid">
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
    </>
  );
}
