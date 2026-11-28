import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { VocabularySentence } from "../api/types";
import { Chip } from "../components/chip";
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
  const [source, setSource] = useState<string>();
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<SentenceSort>("keyword");

  const sentencesOf = (sentences: readonly VocabularySentence[]): JSX.Element => {
    const shown = selectSentences(sentences, { source, query, sort });
    return (
      <>
        <div className="vocabulary-filters">
          <fieldset className="vocabulary-sources">
            <legend className="field-label">Source</legend>
            <Chip label="All" pressed={source === undefined} onPress={() => setSource(undefined)} />
            {sourcesOf(sentences).map((s) => (
              <Chip key={s} label={s} pressed={source === s} onPress={() => setSource(s)} />
            ))}
          </fieldset>
          <FilterInput label="Search" value={query} onChange={setQuery} />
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
        <p className="vocabulary-count muted" aria-live="polite">
          {plural(shown.length, "sentence", "sentences")}
        </p>
        <ul className="sentence-list">
          {shown.map((s) => (
            <VocabularySentenceRow key={`${s.source}:${s.keyword}:${s.text}`} sentence={s} />
          ))}
        </ul>
      </>
    );
  };

  return (
    <VocabularyFrame
      client={client}
      tab="sentences"
      render={(v) => sentencesOf(v.spec.sentences)}
    />
  );
}
