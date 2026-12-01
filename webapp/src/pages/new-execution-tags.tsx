import { type JSX, type KeyboardEvent, useId, useRef } from "react";
import { Icon } from "../components/icon";
import { MAX_TAGS, type WizardAction } from "../state/wizard";

interface NewExecutionTagsProps {
  tags: readonly string[];
  draft: string;
  errors: readonly string[];
  dispatch: (action: WizardAction) => void;
}

// Enter, a comma or leaving the input adds the typed tag; Backspace in an empty input removes the
// last one.
export function NewExecutionTags({
  tags,
  draft,
  errors,
  dispatch,
}: NewExecutionTagsProps): JSX.Element {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>): void => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      dispatch({ type: "tag-add" });
      return;
    }
    const last = tags.at(-1);
    if (e.key === "Backspace" && draft === "" && last !== undefined) {
      dispatch({ type: "tag-remove", tag: last });
    }
  };
  // The removed tag's button is gone: focus goes back to the input.
  const remove = (tag: string): void => {
    dispatch({ type: "tag-remove", tag });
    input.current?.focus();
  };
  const describedBy = [`${id}-hint`, errors.length > 0 ? `${id}-error` : ""]
    .filter((s) => s !== "")
    .join(" ");
  return (
    <div className="field wizard-field">
      <label htmlFor={id} className="field-label">
        Tags
      </label>
      <div className="tag-input">
        {tags.map((tag) => (
          <span key={tag} className="tag-chip">
            {tag}
            <button
              type="button"
              className="tag-chip-remove"
              aria-label={`Remove the tag ${tag}`}
              onClick={() => remove(tag)}
            >
              <Icon name="close" size={14} />
            </button>
          </span>
        ))}
        <input
          ref={input}
          id={id}
          type="text"
          className="tag-input-field"
          placeholder="Add a tag"
          autoComplete="off"
          value={draft}
          aria-describedby={describedBy}
          aria-invalid={errors.length > 0 ? true : undefined}
          onChange={(e) => dispatch({ type: "tag-draft", value: e.target.value })}
          onKeyDown={onKeyDown}
          onBlur={() => dispatch({ type: "tag-add" })}
        />
      </div>
      <p id={`${id}-hint`} className="field-hint" aria-live="polite">
        {tags.length} of {MAX_TAGS} tags used
      </p>
      {/* Mounted before any error, so an error is announced while focus stays in the input. */}
      <div role="alert">
        {errors.length > 0 && (
          <ul id={`${id}-error`} className="field-errors">
            {errors.map((e) => (
              <li key={e}>{e}</li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
