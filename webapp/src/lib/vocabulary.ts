import type { ProjectType, VocabularySentence, VocabularyType } from "../api/types";

export type SentenceSort = "keyword" | "text" | "source";

const CORE = "core";
const KEYWORDS = ["Given", "When", "Then"];

function bySource(a: string, b: string): number {
  if (a === b) {
    return 0;
  }
  if (a === CORE || b === CORE) {
    return a === CORE ? -1 : 1;
  }
  return a.localeCompare(b, "en");
}

// A keyword the list does not know sorts after Then.
function keywordRank(keyword: string): number {
  const i = KEYWORDS.indexOf(keyword);
  return i === -1 ? KEYWORDS.length : i;
}

const matches = (query: string, ...fields: string[]): boolean => {
  const q = query.trim().toLowerCase();
  return q === "" || fields.some((f) => f.toLowerCase().includes(q));
};

export function sourcesOf(sentences: readonly VocabularySentence[]): string[] {
  return [...new Set(sentences.map((s) => s.source))].sort(bySource);
}

export function selectSentences(
  sentences: readonly VocabularySentence[],
  q: { source?: string; query: string; sort: SentenceSort },
): VocabularySentence[] {
  const kept = sentences.filter(
    (s) =>
      (q.source === undefined || s.source === q.source) && matches(q.query, s.text, s.description),
  );
  switch (q.sort) {
    case "keyword":
      return kept;
    case "text":
      return kept.sort((a, b) => a.text.localeCompare(b.text, "en"));
    case "source":
      return kept.sort(
        (a, b) => bySource(a.source, b.source) || keywordRank(a.keyword) - keywordRank(b.keyword),
      );
  }
}

export function selectTypes(types: readonly VocabularyType[], query: string): VocabularyType[] {
  return types.filter((t) => matches(query, t.name, t.description));
}

// A type a project adds in its index file, with the project it is of.
export interface ProjectTypeRow {
  project: string;
  type: ProjectType;
}

export function selectProjectTypes(
  rows: readonly ProjectTypeRow[],
  q: { project?: string; query: string },
): ProjectTypeRow[] {
  return rows.filter(
    (r) =>
      (q.project === undefined || r.project === q.project) &&
      matches(q.query, r.type.name, r.type.description ?? ""),
  );
}

// "11 built-in types, 1 from the configuration, 1 from a project": a part at zero is left out.
export function typesCountText(types: readonly VocabularyType[], fromProjects: number): string {
  const builtin = types.filter((t) => t.builtin).length;
  const configured = types.length - builtin;
  return [
    `${builtin} built-in ${builtin === 1 ? "type" : "types"}`,
    ...(configured === 0 ? [] : [`${configured} from the configuration`]),
    ...(fromProjects === 0
      ? []
      : [`${fromProjects} from ${fromProjects === 1 ? "a project" : "projects"}`]),
  ].join(", ");
}
