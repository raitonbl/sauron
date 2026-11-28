import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Vocabulary } from "../api/types";
import { FilterInput } from "../components/filter-input";
import { plural } from "../lib/format";
import { selectTypes } from "../lib/vocabulary";
import { VocabularyFrame } from "./vocabulary-frame";

interface VocabularyTypesPageProps {
  client: ApiClient;
}

export function VocabularyTypesPage({ client }: VocabularyTypesPageProps): JSX.Element {
  const [query, setQuery] = useState("");

  const typesOf = (vocabulary: Vocabulary): JSX.Element => {
    const shown = selectTypes(vocabulary.spec.types, query);
    return (
      <>
        <div className="vocabulary-filters">
          <FilterInput label="Search" value={query} onChange={setQuery} />
        </div>
        <p className="vocabulary-count muted" aria-live="polite">
          {plural(shown.length, "type", "types")}
        </p>
        <dl className="vocabulary-types">
          {shown.map((t) => (
            <div key={t.name} className="vocabulary-type">
              <dt className="sentence-placeholder">{`{${t.name}}`}</dt>
              <dd>{t.description}</dd>
            </div>
          ))}
        </dl>
        <h2 className="vocabulary-section-title">Dynamic values, usable in any text</h2>
        <dl className="vocabulary-types">
          {vocabulary.spec.dynamicValues.map((d) => (
            <div key={d.path} className="vocabulary-type">
              <dt>
                <code>{d.path}</code>
              </dt>
              <dd>{d.description}</dd>
            </div>
          ))}
        </dl>
      </>
    );
  };

  return <VocabularyFrame client={client} tab="types" render={typesOf} />;
}
