import { type JSX, useId, useState } from "react";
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
  const dynamicId = useId();

  const filters = (): JSX.Element => (
    <div className="vocabulary-filters vocabulary-filters-types">
      <FilterInput
        label="Search"
        value={query}
        onChange={setQuery}
        placeholder="status, table"
        grow
      />
    </div>
  );

  const typesOf = (vocabulary: Vocabulary): JSX.Element => {
    const shown = selectTypes(vocabulary.spec.types, query);
    return (
      <>
        <p className="vocabulary-count muted" aria-live="polite">
          {plural(shown.length, "type", "types")}
        </p>
        <ul className="vocabulary-types">
          {shown.map((t) => (
            <li key={t.name} className="vocabulary-type">
              <span className="vocabulary-type-name">
                <code className="sentence-placeholder">{`{${t.name}}`}</code>
              </span>
              <span className="vocabulary-type-description">{t.description}</span>
              <span className="vocabulary-type-examples">
                {t.examples.map((e) => (
                  <code key={e} className="vocabulary-example">
                    {e}
                  </code>
                ))}
              </span>
            </li>
          ))}
        </ul>
        <section className="vocabulary-dynamic" aria-labelledby={dynamicId}>
          <h2 id={dynamicId} className="vocabulary-section-title">
            Dynamic values, usable in any text
          </h2>
          <dl className="vocabulary-dynamic-values">
            {vocabulary.spec.dynamicValues.map((d) => (
              <div key={d.path}>
                <dt>
                  <code className="sentence-placeholder">{d.path}</code>
                </dt>
                <dd>{d.description}</dd>
              </div>
            ))}
          </dl>
        </section>
      </>
    );
  };

  return <VocabularyFrame client={client} tab="types" filters={filters} render={typesOf} />;
}
