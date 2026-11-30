import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { useResource } from "../hooks/use-resource";
import { filterCollections, workDirectoryOf } from "../state/wizard";

interface NewExecutionCollectionListProps {
  client: ApiClient;
  chosen: string;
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

export function NewExecutionCollectionList({
  client,
  chosen,
  onChoose,
}: NewExecutionCollectionListProps): JSX.Element {
  const loaded = useResource("collections", () => loadCollections(client));
  const [query, setQuery] = useState("");
  if (loaded.status === "loading") {
    return <p className="muted">Loading the collections…</p>;
  }
  if (loaded.status === "failed") {
    return <ErrorNotice error={loaded.error} />;
  }
  const { collections, workDirectory } = loaded.value;
  if (collections.length === 0) {
    return (
      <p className="wizard-collections-empty">
        No collection in{" "}
        {workDirectory === undefined ? (
          "the work directory"
        ) : (
          <strong className="wizard-path">{workDirectory}</strong>
        )}
        . Put each collection in its own folder there.
      </p>
    );
  }
  const shown = filterCollections(collections, query);
  return (
    <div className="wizard-collections">
      <FilterInput label="Filter collections" value={query} onChange={setQuery} />
      <fieldset className="wizard-collections-list">
        <legend className="visually-hidden">Collections</legend>
        {shown.length === 0 && <p className="muted">No collection matches the filter.</p>}
        {shown.map((c) => (
          <label key={c.name} className="wizard-collection">
            <input
              type="radio"
              name="collection"
              value={c.name}
              checked={c.name === chosen}
              onChange={() => onChoose(c.name)}
            />
            <span className="wizard-mono">{c.name}</span>
          </label>
        ))}
      </fieldset>
    </div>
  );
}
