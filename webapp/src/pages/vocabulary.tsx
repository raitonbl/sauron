import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Vocabulary } from "../api/types";
import { EmptyState } from "../components/empty-state";
import { FilterInput } from "../components/filter-input";
import { plural } from "../lib/format";
import { type SentenceSort, selectSentences, sourcesOf } from "../lib/vocabulary";
import { VocabularyFrame } from "./vocabulary-frame";
import { VocabularySentenceRow } from "./vocabulary-sentence";

interface VocabularyPageProps {
  client: ApiClient;
}

const SORTS: readonly [SentenceSort, string][] = [
  ["keyword", "Keyword, then text"],
  ["text", "Text A to Z"],
  ["source", "Source, then keyword"],
];

const isSort = (value: string): value is SentenceSort => SORTS.some(([s]) => s === value);

export function VocabularyPage({ client }: VocabularyPageProps): JSX.Element {
  const sortId = useId();
  const sourceId = useId();
  const [source, setSource] = useState<string>();
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<SentenceSort>("keyword");

  const filters = (v: Vocabulary): JSX.Element => (
    <div className="vocabulary-filters">
      <div className="field">
        <label htmlFor={sourceId} className="field-label">
          Source
        </label>
        <select
          id={sourceId}
          className="input"
          value={source ?? ""}
          onChange={(e) => setSource(e.target.value === "" ? undefined : e.target.value)}
        >
          <option value="">All</option>
          {sourcesOf(v.spec.sentences).map((s) => (
            <option key={s} value={s}>
              {s}
            </option>
          ))}
        </select>
      </div>
      <FilterInput
        label="Search"
        value={query}
        onChange={setQuery}
        placeholder="job status, artifact, {table}"
        grow
      />
      <div className="field">
        <label htmlFor={sortId} className="field-label">
          Sort
        </label>
        <select
          id={sortId}
          className="input"
          value={sort}
          onChange={(e) => isSort(e.target.value) && setSort(e.target.value)}
        >
          {SORTS.map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </div>
    </div>
  );

  const sentencesOf = (v: Vocabulary): JSX.Element => {
    const shown = selectSentences(v.spec.sentences, { source, query, sort });
    return (
      <>
        <p className="vocabulary-count muted" aria-live="polite">
          {plural(shown.length, "sentence", "sentences")}
        </p>
        {shown.length === 0 ? (
          <EmptyState icon="search" title="No sentence matches">
            Check the spelling, or search with fewer words and every source.
          </EmptyState>
        ) : (
          <ul className="sentence-list">
            {shown.map((s) => (
              <VocabularySentenceRow
                key={`${s.source}:${s.keyword}:${s.text}`}
                sentence={s}
                types={v.spec.types}
              />
            ))}
          </ul>
        )}
      </>
    );
  };

  return <VocabularyFrame client={client} tab="sentences" filters={filters} render={sentencesOf} />;
}
