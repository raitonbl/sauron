import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import { errorsUnder, MAX_DESCRIPTION, type WizardAction, type WizardState } from "../state/wizard";
import { NewExecutionCollectionList } from "./new-execution-collection-list";
import { NewExecutionField } from "./new-execution-field";
import { NewExecutionTags } from "./new-execution-tags";

interface NewExecutionCollectionProps {
  client: ApiClient;
  state: WizardState;
  dispatch: (action: WizardAction) => void;
}

export function NewExecutionCollection({
  client,
  state,
  dispatch,
}: NewExecutionCollectionProps): JSX.Element {
  const length = [...state.description].length;
  return (
    <div className="wizard-body">
      <section className="wizard-section" aria-labelledby="wizard-details">
        <h2 id="wizard-details" className="wizard-section-title">
          Details
        </h2>
        <div className="wizard-row">
          <NewExecutionField
            label="Name"
            hint="Filled in from the collection. No other execution may have the same name."
            errors={state.fieldErrors.name}
            input={(props) => (
              <input
                {...props}
                type="text"
                className="input"
                required
                autoComplete="off"
                value={state.name}
                onChange={(e) => dispatch({ type: "name", value: e.target.value })}
              />
            )}
          />
          <NewExecutionTags
            tags={state.tags}
            draft={state.tagDraft}
            errors={errorsUnder(state, "tags")}
            dispatch={dispatch}
          />
        </div>
        <NewExecutionField
          label="Description"
          optional
          hint={`${length} of ${MAX_DESCRIPTION} characters`}
          errors={state.fieldErrors.description}
          input={(props) => (
            <textarea
              {...props}
              className="input wizard-textarea"
              rows={2}
              value={state.description}
              onChange={(e) => dispatch({ type: "description", value: e.target.value })}
            />
          )}
        />
      </section>
      <NewExecutionCollectionList
        client={client}
        chosen={state.collection}
        disabled={state.busy}
        errors={state.fieldErrors.collection}
        onChoose={(value) => dispatch({ type: "collection", value })}
      />
    </div>
  );
}
