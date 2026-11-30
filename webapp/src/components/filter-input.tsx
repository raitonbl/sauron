import { type JSX, useId } from "react";

interface FilterInputProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  grow?: boolean;
}

export function FilterInput({
  label,
  value,
  onChange,
  placeholder,
  grow = false,
}: FilterInputProps): JSX.Element {
  const id = useId();
  return (
    <div className={grow ? "field field-grow" : "field"}>
      <label htmlFor={id} className="field-label">
        {label}
      </label>
      <input
        id={id}
        type="search"
        className="input"
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}
