import type { JSX } from "react";
import type { CollectionParameter, ParameterSchema } from "../api/types";
import { parameterText } from "../lib/parameter-schema";
import type { FieldInputProps } from "./new-execution-field";

interface NewExecutionParameterInputProps {
  parameter: CollectionParameter;
  field: FieldInputProps;
  value: string;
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
        required
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onBlur}
      >
        {parameter.default === undefined && <option value="">Choose a value</option>}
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
      required
      autoComplete="off"
      placeholder={examples?.[0]}
      {...(mode === undefined ? { minLength: schema.minLength, maxLength: schema.maxLength } : {})}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
    />
  );
}
