import { type JSX, useId } from "react";
import type { Info, Project } from "../api/types";
import { Icon } from "../components/icon";
import { selectionSummary } from "../state/files";
import { parameterValue, type WizardState } from "../state/wizard";

interface NewExecutionConfirmProps {
  project: Project;
  state: WizardState;
  info: Info;
}

export function NewExecutionConfirm({
  project,
  state,
  info,
}: NewExecutionConfirmProps): JSX.Element {
  const id = useId();
  const scanned = state.scanned ?? [];
  return (
    <section className="wizard-review" aria-labelledby={id}>
      <h2 id={id} className="wizard-section-title">
        Summary
      </h2>
      <dl className="wizard-facts">
        <div>
          <dt>Project</dt>
          <dd className="wizard-mono">{project.name}</dd>
        </div>
        <div>
          <dt>Source</dt>
          {project.kind === "local" || project.uri === undefined ? (
            <dd className="wizard-mono">{project.path}</dd>
          ) : (
            <dd>
              <span className="wizard-mono">{project.uri}</span>
              <span className="wizard-source-at muted">
                <span className="wizard-mono">{project.ref}</span>
                {project.subPath !== undefined && project.subPath !== "" && (
                  <>
                    , <span className="wizard-mono">{project.subPath}</span>
                  </>
                )}
                .
                {state.commit !== undefined && (
                  <>
                    {" "}
                    At commit <code title={state.commit}>{state.commit.slice(0, 7)}</code>, fetched
                    when this execution was opened.
                  </>
                )}
              </span>
            </dd>
          )}
        </div>
        <div>
          <dt>Name</dt>
          <dd>{state.name}</dd>
        </div>
        {state.description.trim() !== "" && (
          <div>
            <dt>Description</dt>
            <dd>{state.description.trim()}</dd>
          </div>
        )}
        {state.validation !== undefined && (
          <div>
            <dt>Scope</dt>
            <dd className="wizard-scope-fact">
              {selectionSummary(state.selection, state.validation)}
              {/* Start is reached only once the selected files hold no problem. */}
              <span className="badge badge-passed">
                <Icon name="check" size={13} />
                OK
              </span>
            </dd>
          </div>
        )}
        {scanned.length > 0 && (
          <div>
            <dt>Parameters</dt>
            <dd className="wizard-mono">
              {scanned.map((p) => (
                <span key={p.name} className="wizard-parameter-line">
                  {parameterValue(state, p.name).trim() === "" ? (
                    <>
                      {p.name} <span className="muted">: each scenario's own value</span>
                    </>
                  ) : (
                    `${p.name} = ${parameterValue(state, p.name)}`
                  )}
                </span>
              ))}
            </dd>
          </div>
        )}
        <div>
          <dt>Maximum concurrency</dt>
          <dd>
            <span className="wizard-mono">{state.maximumConcurrency}</span>{" "}
            <span className="muted">of {info.maximumConcurrency} allowed</span>
          </dd>
        </div>
      </dl>
    </section>
  );
}
