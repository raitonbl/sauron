import { type JSX, useEffect, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";
import { filterCollections, workDirectoryOf } from "../state/wizard";

interface NewExecutionCollectionListProps {
  client: ApiClient;
  chosen: string;
  // While a validation is in flight, the collection it checks cannot change.
  disabled: boolean;
  errors?: readonly string[];
  onChoose: (collection: string) => void;
}

// The configuration is read only to name the work directory when it holds no collection.
async function loadCollections(client: ApiClient) {
  const { items } = await client.listCollections();
  if (items.length > 0) {
    return { collections: items };
  }
  const configuration = await client.listConfiguration().catch(() => undefined);
  return {
    collections: items,
    workDirectory: configuration && workDirectoryOf(configuration.items),
  };
}

// Loading, empty and error are told in one polite live region, kept mounted between them so each
// change is announced.
export function NewExecutionCollectionList({
  client,
  chosen,
  disabled,
  errors = [],
  onChoose,
}: NewExecutionCollectionListProps): JSX.Element {
  // Each Try again is a new key, which loads the collections again.
  const [attempt, setAttempt] = useState(0);
  const loaded = useResource(`collections-${attempt}`, () => loadCollections(client));
  const [query, setQuery] = useState("");
  const collections = loaded.status === "ready" ? loaded.value.collections : [];
  const workDirectory = loaded.status === "ready" ? loaded.value.workDirectory : undefined;
  const shown = filterCollections(collections, query);
  // Try again stays mounted while its retry loads, so focus stays on it; once loaded, focus left on the
  // page goes to the first control, else to the status, in place of the button that is gone.
  const retrying = loaded.status === "loading" && attempt > 0;
  const root = useRef<HTMLElement>(null);
  useEffect(() => {
    if (loaded.status !== "ready" || attempt === 0 || document.activeElement !== document.body) {
      return;
    }
    const target =
      root.current?.querySelector("input") ??
      root.current?.querySelector<HTMLElement>("[role=status]");
    target?.focus();
  }, [loaded.status, attempt]);
  return (
    <section
      className="wizard-section wizard-collections"
      aria-labelledby="wizard-collection"
      ref={root}
    >
      <div className="wizard-section-head">
        <div>
          <h2 id="wizard-collection" className="wizard-section-title">
            Collection
          </h2>
          <p className="field-hint">The collections of the work directory</p>
        </div>
        {collections.length > 0 && (
          <FilterInput label="Filter collections" value={query} onChange={setQuery} />
        )}
      </div>
      <div role="status" tabIndex={-1}>
        {loaded.status === "loading" && <p className="muted">Loading the collections…</p>}
        {loaded.status === "failed" && <ErrorNotice error={loaded.error} alert={false} />}
        {loaded.status === "ready" && collections.length === 0 && (
          <p className="wizard-collections-empty">
            No collection in{" "}
            {workDirectory === undefined ? (
              "the work directory"
            ) : (
              <strong className="wizard-path">{workDirectory}</strong>
            )}
            . Put each collection in its own folder there.
          </p>
        )}
      </div>
      {(loaded.status === "failed" || retrying) && (
        <button
          type="button"
          className="button"
          aria-disabled={retrying}
          onClick={() => retrying || setAttempt((a) => a + 1)}
        >
          Try again
        </button>
      )}
      {collections.length > 0 && (
        <fieldset
          className="wizard-collections-list"
          aria-describedby={errors.length > 0 ? "wizard-collection-error" : undefined}
        >
          <legend className="visually-hidden">Collections</legend>
          {shown.length === 0 && <p className="muted">No collection matches the filter.</p>}
          {shown.map((c) => (
            <label key={c.name} className="wizard-collection">
              <input
                type="radio"
                name="collection"
                value={c.name}
                checked={c.name === chosen}
                disabled={disabled}
                aria-invalid={errors.length > 0 ? true : undefined}
                onChange={() => onChoose(c.name)}
              />
              <span className="wizard-collection-icon">
                <Icon name="folder" size={20} />
              </span>
              <span className="wizard-mono wizard-collection-name" title={c.name}>
                {c.name}
              </span>
              <span className="wizard-collection-count">
                {plural(c.numberOfFeatures, "file", "files")}
              </span>
            </label>
          ))}
        </fieldset>
      )}
      {errors.length > 0 && (
        <ul id="wizard-collection-error" className="field-errors">
          {errors.map((e) => (
            <li key={e}>{e}</li>
          ))}
        </ul>
      )}
    </section>
  );
}
