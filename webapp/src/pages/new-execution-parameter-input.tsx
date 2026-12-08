import type { JSX } from "react";
import type { ParameterSchema, ProjectParameter } from "../api/types";
import { parameterText } from "../lib/parameter-schema";
import type { FieldInputProps } from "./new-execution-field";

interface NewExecutionParameterInputProps {
  parameter: ProjectParameter;
  field: FieldInputProps;
  value: string;
  // What an empty value means when one may be left empty; without it, a value is required.
  optional?: string;
  onChange: (value: string) => void;
  onBlur: () => void;
}

const BOOLEAN_LABELS: Readonly<Record<string, string>> = { true: "yes", false: "no" };
// Text, not type="number": what is typed reaches the check as typed, unreadable text included.
const INPUT_MODES: Partial<Record<ParameterSchema["type"], "numeric" | "decimal">> = {
  integer: "numeric",
  number: "decimal",
};

export function NewExecutionParameterInput({
  parameter,
  field,
  value,
  optional,
  onChange,
  onBlur,
}: NewExecutionParameterInputProps): JSX.Element {
  const { schema, examples } = parameter;
  const values =
    schema.enum?.map(parameterText) ?? (schema.type === "boolean" ? ["true", "false"] : undefined);
  const choices = values?.map((v): [string, string] => [
    v,
    schema.type === "boolean" ? (BOOLEAN_LABELS[v] ?? v) : v,
  ]);
  if (choices !== undefined) {
    return (
      <select
        {...field}
        className="input input-mono"
        required={optional === undefined}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onBlur}
      >
        {(optional !== undefined || parameter.default === undefined) && (
          <option value="">{optional ?? "Choose a value"}</option>
        )}
        {choices.map(([v, label]) => (
          <option key={v} value={v}>
            {label}
          </option>
        ))}
      </select>
    );
  }
  const mode = INPUT_MODES[schema.type];
  return (
    <input
      {...field}
      type="text"
      inputMode={mode}
      className={mode === undefined ? "input input-mono" : "input input-mono wizard-number"}
      required={optional === undefined}
      autoComplete="off"
      placeholder={optional ?? examples?.[0]}
      {...(mode === undefined ? { minLength: schema.minLength, maxLength: schema.maxLength } : {})}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}
