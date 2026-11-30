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
  boxed?: boolean;
}

export function NewExecutionField({
  label,
  hint,
  errors = [],
  input,
  boxed = false,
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
  return (
    <div className="field wizard-field">
      <label htmlFor={id} className="field-label">
        {label}
      </label>
      {boxed ? (
        <div className="wizard-pick">
          {control}
          {hintText}
        </div>
      ) : (
        <>
          {control}
          {hintText}
        </>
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
