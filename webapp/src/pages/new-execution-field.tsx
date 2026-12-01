import { type JSX, useId } from "react";

export interface FieldInputProps {
  id: string;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
}

interface NewExecutionFieldProps {
  label: string;
  optional?: boolean;
  // Marks the label with *; the input carries required itself.
  required?: boolean;
  mono?: boolean;
  hint?: string;
  errors?: readonly string[];
  // Errors that arrive while focus stays near the input, as on leaving it, are announced.
  announce?: boolean;
  input: (props: FieldInputProps) => JSX.Element;
}

export function NewExecutionField({
  label,
  optional = false,
  required = false,
  mono = false,
  hint,
  errors = [],
  announce = false,
  input,
}: NewExecutionFieldProps): JSX.Element {
  const id = useId();
  const hintId = `${id}-hint`;
  const errorId = `${id}-error`;
  const describedBy = [hint === undefined ? "" : hintId, errors.length === 0 ? "" : errorId]
    .filter((s) => s !== "")
    .join(" ");
  const control = input({
    id,
    ...(describedBy === "" ? {} : { "aria-describedby": describedBy }),
    ...(errors.length === 0 ? {} : { "aria-invalid": true }),
  });
  const hintText = hint !== undefined && (
    <p id={hintId} className="field-hint">
      {hint}
    </p>
  );
  const errorList = errors.length > 0 && (
    <ul id={errorId} className="field-errors">
      {errors.map((e) => (
        <li key={e}>{e}</li>
      ))}
    </ul>
  );
  return (
    <div className="field wizard-field">
      <label htmlFor={id} className={mono ? "field-label field-label-mono" : "field-label"}>
        {label}
        {required && (
          <span className="field-required" aria-hidden="true">
            {" "}
            *
          </span>
        )}
        {optional && <span className="field-optional"> (optional)</span>}
      </label>
      {control}
      {hintText}
      {announce ? <div role="alert">{errorList}</div> : errorList}
    </div>
  );
}
