import { type JSX, useId } from "react";

export interface FieldInputProps {
  id: string;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
}

interface NewExecutionFieldProps {
  label: string;
  hint?: string;
  errors?: readonly string[];
  input: (props: FieldInputProps) => JSX.Element;
}

export function NewExecutionField({
  label,
  hint,
  errors = [],
  input,
}: NewExecutionFieldProps): JSX.Element {
  const id = useId();
  const hintId = `${id}-hint`;
  const errorId = `${id}-error`;
  const describedBy = [hint === undefined ? "" : hintId, errors.length === 0 ? "" : errorId]
    .filter((s) => s !== "")
    .join(" ");
  return (
    <div className="field wizard-field">
      <label htmlFor={id} className="field-label">
        {label}
      </label>
      {input({
        id,
        ...(describedBy === "" ? {} : { "aria-describedby": describedBy }),
        ...(errors.length === 0 ? {} : { "aria-invalid": true }),
      })}
      {hint !== undefined && (
        <p id={hintId} className="field-hint">
          {hint}
        </p>
      )}
      {errors.length > 0 && (
        <ul id={errorId} className="field-errors">
          {errors.map((e) => (
            <li key={e}>{e}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
