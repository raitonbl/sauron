import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import { Icon } from "../components/icon";
import { NewExecutionCollectionList } from "./new-execution-collection-list";

interface NewExecutionCollectionProps {
  client: ApiClient;
  collection: string;
  errors?: readonly string[];
  // While a validation is in flight, the collection it checks cannot change.
  disabled?: boolean;
  onChoose: (collection: string) => void;
}

// A disclosure: Choose shows the collections as a radio group, so arrow keys pick one natively.
export function NewExecutionCollection({
  client,
  collection,
  errors = [],
  disabled = false,
  onChoose,
}: NewExecutionCollectionProps): JSX.Element {
  const [open, setOpen] = useState(false);
  const id = useId();
  const describedBy = [
    `${id}-label`,
    `${id}-value`,
    `${id}-hint`,
    errors.length > 0 && `${id}-error`,
  ]
    .filter((s) => s !== false)
    .join(" ");
  return (
    <div className="field wizard-field">
      <span id={`${id}-label`} className="field-label">
        Collection
      </span>
      <div className="wizard-pick">
        <div className="wizard-pick-row">
          <button
            type="button"
            className="button"
            aria-expanded={open}
            aria-controls={`${id}-list`}
            aria-describedby={describedBy}
            aria-invalid={errors.length > 0 ? true : undefined}
            disabled={disabled}
            onClick={() => setOpen(!open)}
          >
            <Icon name="folder" size={16} />
            Choose
          </button>
          <span id={`${id}-value`} className="wizard-pick-value wizard-mono" title={collection}>
            {collection === "" ? "No collection chosen" : collection}
          </span>
        </div>
        <p id={`${id}-hint`} className="field-hint">
          The collection intended to execute
        </p>
        {open && (
          <div id={`${id}-list`}>
            <NewExecutionCollectionList
              client={client}
              chosen={collection}
              disabled={disabled}
              onChoose={onChoose}
            />
          </div>
        )}
      </div>
      {errors.length > 0 && (
        <ul id={`${id}-error`} className="field-errors">
          {errors.map((e) => (
            <li key={e}>{e}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
