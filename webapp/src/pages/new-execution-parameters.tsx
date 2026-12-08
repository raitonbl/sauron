import { type JSX, useId } from "react";
import type { Info, Project, ProjectParameter } from "../api/types";
import { Icon } from "../components/icon";
import { plural } from "../lib/format";
import {
  parameterCovered,
  parameterValue,
  presetValues,
  unlistedParameterErrors,
  type WizardAction,
  type WizardState,
} from "../state/wizard";
import { NewExecutionField } from "./new-execution-field";
import { NewExecutionParameterInput } from "./new-execution-parameter-input";
import { NewExecutionPresets } from "./new-execution-presets";

interface NewExecutionParametersProps {
  project: Project;
  state: WizardState;
  info: Info;
  dispatch: (action: WizardAction) => void;
}

const COVERED = "Override for every scenario";

// What a parameter left empty gives each scenario, and the hint that says which value is used.
function sources(state: WizardState, p: ProjectParameter): { hint: string; details?: JSX.Element } {
  if (!parameterCovered(state, p)) {
    return {
      hint: "No preset or shared value sets it. Typed for this execution, for every scenario.",
    };
  }
  const project = p.value ?? p.default;
  const rows = [
    ...presetValues(state, p.name).map((v) => [v.preset, v.value] as const),
    ...(project === undefined
      ? []
      : [
          [
            p.value === undefined ? "Project, its default" : "Project, its shared value",
            project,
          ] as const,
        ]),
  ];
  return {
    hint:
      parameterValue(state, p.name).trim() === ""
        ? "Empty: each scenario uses its value below."
        : "Overrides every scenario. The values below are not used.",
    details: (
      <dl className="preset-values" aria-label={`What ${p.name} is without a value`}>
        {rows.map(([source, value]) => (
          <div key={source} className="preset-value">
            <dt>{source}</dt>
            <dd className="wizard-mono">{value}</dd>
          </div>
        ))}
      </dl>
    ),
  };
}

export function NewExecutionParameters({
  project,
  state,
  info,
  dispatch,
}: NewExecutionParametersProps): JSX.Element {
  const id = useId();
  const scanned = state.scanned ?? [];
  // While a refused create rescans, the error may yet find its input.
  const unlisted = state.busy ? [] : unlistedParameterErrors(state);
  const lead =
    scanned.length === 0
      ? "The scenarios to run use no parameter."
      : "The parameters the scenarios to run use. Leave a field empty and each scenario keeps its preset's value, else the project's shared value, else the default. A value typed here beats them all, for every scenario.";
  return (
    <div className="wizard-body">
      <NewExecutionPresets state={state} />
      <section className="wizard-section" aria-labelledby={`${id}-parameters`}>
        <h2 id={`${id}-parameters`} className="wizard-section-title">
          Parameters
        </h2>
        <p className="field-hint">{lead}</p>
        {unlisted.length > 0 && (
          <div role="alert" className="notice notice-error">
            <p className="notice-title">{unlisted.join(" ")}</p>
          </div>
        )}
        {scanned.map((p) => {
          const covered = parameterCovered(state, p);
          const { hint, details } = sources(state, p);
          return (
            <NewExecutionField
              key={p.name}
              label={p.name}
              mono
              required={!covered}
              hint={[
                p.description,
                `Used in ${plural(p.numberOfScenarios, "scenario", "scenarios")}`,
                hint,
              ]
                .filter((s) => s !== undefined)
                .map((s) => (/[.!?]$/.test(s) ? s : `${s}.`))
                .join(" ")}
              details={details}
              errors={state.fieldErrors[`parameters.${p.name}`]}
              announce
              input={(props) => (
                <NewExecutionParameterInput
                  parameter={p}
                  field={props}
                  value={parameterValue(state, p.name)}
                  optional={covered ? COVERED : undefined}
                  onChange={(value) => dispatch({ type: "parameter", name: p.name, value })}
                  onBlur={() => dispatch({ type: "parameter-blur", name: p.name })}
                />
              )}
            />
          );
        })}
        {scanned.length > 0 && (
          <p className="field-hint">
            A value changed here is used by this execution only. It is never saved to the project.
          </p>
        )}
      </section>
      <section className="wizard-section" aria-labelledby={`${id}-configuration`}>
        <h2 id={`${id}-configuration`} className="wizard-section-title">
          Configuration
        </h2>
        <p className="field-hint">How this execution runs.</p>
        <NewExecutionField
          label="Maximum concurrency"
          hint={`Scenarios that may run at the same time. This machine allows up to ${info.maximumConcurrency}.`}
          errors={state.fieldErrors.maximumConcurrency}
          input={(props) => (
            <input
              {...props}
              type="number"
              className="input input-mono wizard-number"
              required
              min={1}
              max={info.maximumConcurrency}
              step={1}
              value={Number.isNaN(state.maximumConcurrency) ? "" : state.maximumConcurrency}
              onChange={(e) =>
                dispatch({
                  type: "concurrency",
                  value: e.target.value === "" ? Number.NaN : Number(e.target.value),
                })
              }
            />
          )}
        />
        {project.kind === "git" && (
          <div className="wizard-field">
            <p className="field-label">Git ref</p>
            <p className="wizard-mono">
              <Icon name="branch" size={16} /> {project.ref}
            </p>
            <p className="field-hint">
              Set on the project. Fetched when this execution was opened: it runs commit{" "}
              <code title={state.commit}>{state.commit?.slice(0, 7)}</code>, kept with the
              execution.
            </p>
          </div>
        )}
      </section>
    </div>
  );
}
