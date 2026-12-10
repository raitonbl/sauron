import type { JSX } from "react";
import type { Scenario } from "../api/types";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { elapsedClock } from "../lib/format";
import { outsideError, outsideErrorText, scenarioDetails, visibleTags } from "../lib/scenario";
import { StepTimeline } from "./step-timeline";

interface ScenarioBodyProps {
  scenario: Scenario;
  summary: string;
  engineName: string;
  executionId: string;
  now: number;
}

export function ScenarioBody({
  scenario,
  summary,
  engineName,
  executionId,
  now,
}: ScenarioBodyProps): JSX.Element {
  const took = elapsedClock(scenario.startDate, scenario.completionDate, now);
  const details = scenarioDetails(scenario, engineName);
  const sub = { executionId, scenarioId: scenario.id };
  const tags = visibleTags(scenario.tag);
  const error = outsideError(scenario);
  return (
    <>
      <section className="scenario-hero">
        <div className="scenario-hero-main">
          <h1 className="page-title page-title-s">{scenario.name}</h1>
          <p className="scenario-facts">
            <StateBadge state={scenario.state} />
            {scenario.reason !== undefined && (
              <span className="scenario-reason">{scenario.reason}</span>
            )}
            {took !== "" && <span className="scenario-clock">{took}</span>}
            {tags.shown.map((tag) => (
              <span key={tag} className="pill">
                {tag}
              </span>
            ))}
            {tags.more > 0 && <span className="pill">{`+${tags.more} more`}</span>}
          </p>
          <p className="page-lead page-lead-s">{summary}</p>
        </div>
        <nav aria-label="Scenario records" className="scenario-links">
          <Link to={{ page: "logs", ...sub }} className="button scenario-link">
            <Icon name="logs" size={15} />
            {scenario.state === "RUNNING" && <span aria-hidden="true" className="scenario-live" />}
            Logs
          </Link>
          <Link to={{ page: "traces", ...sub }} className="button scenario-link">
            <Icon name="traces" size={15} />
            Traces
          </Link>
        </nav>
      </section>
      <section className="scenario-panel" aria-labelledby="scenario-details-title">
        <h2 id="scenario-details-title" className="scenario-panel-title">
          Details
        </h2>
        <dl className="scenario-details">
          {details.map((d) => {
            const text =
              d.lead === undefined ? (
                d.value
              ) : (
                <>
                  <span className="scenario-detail-cut">{d.lead}</span> <span>({d.value})</span>
                </>
              );
            const lead = d.lead === undefined ? undefined : "scenario-detail-lead";
            return (
              <div key={`${d.label}${d.value}`} className="scenario-detail">
                <dt>{d.label}</dt>
                <dd>
                  {d.href === undefined ? (
                    <span className={lead}>{text}</span>
                  ) : (
                    <a href={d.href} className={lead} target="_blank" rel="noreferrer noopener">
                      {text}
                    </a>
                  )}
                </dd>
              </div>
            );
          })}
        </dl>
      </section>
      {error !== undefined && (
        <section className="outside-error" aria-labelledby="scenario-error-title">
          <h2 id="scenario-error-title" className="outside-error-title">
            <Icon name="warning" size={15} />
            Error outside the steps
          </h2>
          <p>{outsideErrorText(scenario)}</p>
          <pre className="outside-error-text">{error}</pre>
        </section>
      )}
      <section className="scenario-steps" aria-labelledby="scenario-steps-title">
        <h2 id="scenario-steps-title" className="section-title">
          Steps
        </h2>
        <StepTimeline steps={scenario.step ?? []} now={now} />
      </section>
    </>
  );
}
