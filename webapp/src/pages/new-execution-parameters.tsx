import { type JSX, useId } from "react";
import type { Info, Project, ProjectParameter } from "../api/types";
import { Field } from "../components/field";
import { Icon } from "../components/icon";
import { plural } from "../lib/format";
import { missingValueError } from "../lib/parameter-schema";
import { valueSourceText } from "../lib/preset";
import {
  parameterCovered,
  parameterValue,
  presetValues,
  unlistedParameterErrors,
  type WizardAction,
  type WizardState,
} from "../state/wizard";
import { NewExecutionParameterInput } from "./new-execution-parameter-input";
import { NewExecutionPresets } from "./new-execution-presets";

interface NewExecutionParametersProps {
  project: Project;
  state: WizardState;
  info: Info;
  dispatch: (action: WizardAction) => void;
}

const COVERED = "Override for every scenario";

const sentence = (s: string): string => (/[.!?]$/.test(s) ? s : `${s}.`);

// What the step asks, by what gives the parameters a value when a field is left empty.
function leadOf(state: WizardState, grouped: boolean): string {
  const scanned = state.scanned ?? [];
  if (scanned.length === 0) {
    return "The scenarios to run use no parameter.";
  }
  const need = scanned.length === 1 ? "It needs a value." : `All ${scanned.length} need a value.`;
  if (!scanned.some((p) => parameterCovered(state, p))) {
    return `The parameters the project defines. ${need}`;
  }
  return grouped
    ? `The parameters the project defines. ${need} Leave a field empty and each scenario keeps its preset's value, or the project's. A value typed in a field overrides every scenario, presets included.`
    : `The parameters the project defines. ${need} Leave a field empty and each scenario keeps the project's value. A value typed in a field overrides it for every scenario.`;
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
  // Whether a preset gives some selected scenario its values.
  const grouped = (state.presets ?? []).some((p) => p.numberOfScenarios > 0);
  return (
    <div className="params-step">
      <NewExecutionPresets state={state} />
      <div className="params-columns">
        <section className="params-card params-card-wide" aria-labelledby={`${id}-parameters`}>
          <h2 id={`${id}-parameters`} className="params-title">
            Parameters
          </h2>
          <p className="params-card-lead">{leadOf(state, grouped)}</p>
          {unlisted.length > 0 && (
            <div role="alert" className="notice notice-error">
              <p className="notice-title">{unlisted.join(" ")}</p>
            </div>
          )}
          {scanned.map((p) => (
            <ParameterField
              key={p.name}
              id={`${id}-${p.name}`}
              parameter={p}
              state={state}
              grouped={grouped}
              dispatch={dispatch}
            />
          ))}
          {scanned.length > 0 && (
            <p className="params-card-foot">
              {grouped
                ? "A value typed here is used by this execution only. It is never saved to the project or to a preset."
                : "A value changed here is used by this execution only. It is never saved to the project."}
            </p>
          )}
        </section>
        <section className="params-card params-card-side" aria-labelledby={`${id}-configuration`}>
          <h2 id={`${id}-configuration`} className="params-title">
            Configuration
          </h2>
          <p className="params-card-lead">How this execution runs.</p>
          <div className="params-config">
            <Field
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
          </div>
          {project.kind === "git" && (
            <div className="params-config">
              <p className="params-config-label">Git ref</p>
              <p className="params-config-ref">
                <Icon name="branch" size={15} /> {project.ref}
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
    </div>
  );
}

interface ParameterFieldProps {
  id: string;
  parameter: ProjectParameter;
  state: WizardState;
  grouped: boolean;
  dispatch: (action: WizardAction) => void;
}

// One parameter: what it is beside its input, then where its value comes from.
function ParameterField({
  id,
  parameter: p,
  state,
  grouped,
  dispatch,
}: ParameterFieldProps): JSX.Element {
  const covered = parameterCovered(state, p);
  const typed = parameterValue(state, p.name).trim() !== "";
  const missing = !covered && !typed;
  // A missing value is told before Next is pressed; the reducer's same sentence is not repeated.
  const errors = [
    ...new Set([
      ...(missing ? [missingValueError(p.name)] : []),
      ...(state.fieldErrors[`parameters.${p.name}`] ?? []),
    ]),
  ];
  const project = p.value ?? p.default;
  const source = valueSourceText(p);
  const hint = covered
    ? typed
      ? "Overrides every scenario. The values below are not used."
      : "Empty: each scenario uses its value below."
    : grouped
      ? "No preset or shared value sets it. Typed for this execution, for every scenario."
      : "No shared value. Typed for this execution.";
  const describedBy = [
    `${id}-about`,
    missing ? "" : `${id}-hint`,
    covered ? `${id}-sources` : "",
    errors.length === 0 ? "" : `${id}-error`,
  ]
    .filter((s) => s !== "")
    .join(" ");
  const overriding = covered && typed;
  return (
    <div className={overriding ? "params-field params-field-overriding" : "params-field"}>
      <div className="params-field-about">
        <label htmlFor={id} className="params-name">
          {p.name}
          {!covered && (
            <span className="field-required" aria-hidden="true">
              {" "}
              *
            </span>
          )}
        </label>
        <span id={`${id}-about`} className="field-hint">
          {[p.description, `Used in ${plural(p.numberOfScenarios, "scenario", "scenarios")}`]
            .filter((s) => s !== undefined)
            .map(sentence)
            .join(" ")}
        </span>
      </div>
      <div className="params-field-value">
        <NewExecutionParameterInput
          parameter={p}
          field={{
            id,
            "aria-describedby": describedBy,
            ...(errors.length === 0 ? {} : { "aria-invalid": true }),
          }}
          value={parameterValue(state, p.name)}
          optional={covered ? COVERED : undefined}
          onChange={(value) => dispatch({ type: "parameter", name: p.name, value })}
          onBlur={() => dispatch({ type: "parameter-blur", name: p.name })}
        />
        {!missing && (
          <p id={`${id}-hint`} className="field-hint params-field-hint">
            {hint}
          </p>
        )}
        {covered && (
          <dl
            id={`${id}-sources`}
            className="params-sources"
            aria-label={`What ${p.name} is without a value`}
          >
            {presetValues(state, p.name).map((v) => (
              <div key={v.preset} className="params-source">
                <dt>
                  <span className="preset-chip">{v.preset}</span>
                </dt>
                <dd>
                  <span className="params-source-value">{v.value}</span>
                </dd>
              </div>
            ))}
            {project !== undefined && (
              <div className="params-source">
                <dt>
                  <span className="params-source-project">Project</span>
                </dt>
                <dd>
                  <span className="params-source-value">{project}</span>
                  {source !== undefined && <span className="muted"> {source}</span>}
                </dd>
              </div>
            )}
          </dl>
        )}
        <div role="alert">
          {errors.length > 0 && (
            <ul id={`${id}-error`} className="field-errors">
              {errors.map((e) => (
                <li key={e}>
                  <Icon name="warning" size={14} />
                  {e}
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  );
}
