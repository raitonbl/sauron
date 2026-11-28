import type { JSX } from "react";
import type { Scenario } from "../api/types";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { clock, elapsed } from "../lib/format";
import { scenarioDetails, stepStatus } from "../lib/scenario";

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
  const took = elapsed(scenario.startDate, scenario.completionDate, now);
  const details = scenarioDetails(scenario, engineName);
  const sub = { executionId, scenarioId: scenario.id };
  return (
    <>
      <section className="feature-hero">
        <h1 className="page-title">{scenario.name}</h1>
        <p className="feature-hero-facts">
          <StateBadge state={scenario.state} />
          {scenario.reason !== undefined && (
            <span className="scenario-reason">{scenario.reason}</span>
          )}
          <span className="execution-clock">{took === undefined ? "" : clock(took, "ms")}</span>
          {(scenario.tag ?? []).map((tag) => (
            <span key={tag} className="pill">
              {tag}
            </span>
          ))}
        </p>
        <p className="home-lead">{summary}</p>
        <nav aria-label="Scenario records" className="scenario-links">
          <Link to={{ page: "logs", ...sub }} className="button scenario-link">
            Logs
          </Link>
          <Link to={{ page: "traces", ...sub }} className="button scenario-link">
            Traces
          </Link>
        </nav>
      </section>
      <section className="scenario-panel" aria-labelledby="scenario-details-title">
        <h2 id="scenario-details-title" className="home-section-title">
          Details
        </h2>
        <dl className="scenario-details">
          {details.map((d) => (
            <div key={`${d.label}${d.value}`} className="scenario-detail">
              <dt>{d.label}</dt>
              <dd>
                {d.href === undefined ? (
                  d.value
                ) : (
                  <a href={d.href} target="_blank" rel="noreferrer noopener">
                    {d.value}
                  </a>
                )}
              </dd>
            </div>
          ))}
        </dl>
      </section>
      {scenario.error !== undefined && <pre className="scenario-error">{scenario.error}</pre>}
      <section className="scenario-panel" aria-labelledby="scenario-steps-title">
        <h2 id="scenario-steps-title" className="home-section-title">
          Steps
        </h2>
        <ol className="scenario-steps">
          {(scenario.step ?? []).map((step) => (
            <li
              key={step.index}
              className={`scenario-step scenario-step-${(step.state ?? "none").toLowerCase()}`}
            >
              <div className="scenario-step-line">
                <span>
                  <span className="scenario-step-keyword">{step.keyword}</span> {step.text}
                </span>
                <span className="scenario-step-status">{stepStatus(step, now)}</span>
              </div>
              {(step.state === "FAILED" || step.state === "ERRORED") &&
                step.error !== undefined && <pre className="scenario-error">{step.error}</pre>}
            </li>
          ))}
        </ol>
      </section>
    </>
  );
}
