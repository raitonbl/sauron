import { describe, expect, test } from "bun:test";
import type { VocabularySentence, VocabularyType } from "../api/types";
import { type SentenceSort, selectSentences, selectTypes, sourcesOf } from "./vocabulary";

const sentence = (
  keyword: string,
  text: string,
  source: string,
  description = "",
): VocabularySentence => ({
  keyword,
  text,
  description,
  example: "",
  source,
  parameters: [],
});

const SENTENCES: readonly VocabularySentence[] = [
  sentence("Then", "the job should pass", "npm"),
  sentence("Given", "the branch {branch}", "core"),
  sentence("When", "an artifact is downloaded", "core"),
  sentence("Given", "the npm package is staged", "npm", "Stages the ARTIFACT version."),
  sentence("Then", "the exit code should be {int}", "core"),
  sentence("When", "the package is published", "npm"),
];

const texts = (s: readonly VocabularySentence[]): string[] => s.map((x) => x.text);

describe("TestSelectSentences", () => {
  test.each<[string, { source?: string; query: string; sort: SentenceSort }, string[]]>([
    [
      "source npm keeps only npm's",
      { source: "npm", query: "", sort: "keyword" },
      ["the job should pass", "the npm package is staged", "the package is published"],
    ],
    [
      "query matches text and description, case-insensitive",
      { query: "artifact", sort: "keyword" },
      ["an artifact is downloaded", "the npm package is staged"],
    ],
    [
      "text sorts A to Z by text",
      { query: "", sort: "text" },
      [
        "an artifact is downloaded",
        "the branch {branch}",
        "the exit code should be {int}",
        "the job should pass",
        "the npm package is staged",
        "the package is published",
      ],
    ],
    [
      "source sorts by source, then Given, When, Then",
      { query: "", sort: "source" },
      [
        "the branch {branch}",
        "an artifact is downloaded",
        "the exit code should be {int}",
        "the npm package is staged",
        "the package is published",
        "the job should pass",
      ],
    ],
    ["keyword keeps the document's order", { query: "", sort: "keyword" }, texts(SENTENCES)],
    [
      "source and query together",
      { source: "core", query: "BRANCH", sort: "keyword" },
      ["the branch {branch}"],
    ],
  ])("%s", (_, q, want) => {
    // Arrange
    const sentences = SENTENCES;
    // Act
    const got = selectSentences(sentences, q);
    // Assert
    expect(texts(got)).toEqual(want);
  });
});

describe("TestSourcesOf", () => {
  test.each<[string, string[], string[]]>([
    ["distinct, core first", ["npm", "core", "npm"], ["core", "npm"]],
    [
      "the rest A to Z",
      ["maven", "deployer", "core", "auditor"],
      ["core", "auditor", "deployer", "maven"],
    ],
    ["no core", ["npm"], ["npm"]],
    ["none", [], []],
  ])("%s", (_, sources, want) => {
    // Arrange
    const sentences = sources.map((s) => sentence("Given", "x", s));
    // Act
    const got = sourcesOf(sentences);
    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestSelectTypes", () => {
  const type = (name: string, description: string): VocabularyType => ({
    name,
    description,
    schema: {},
    examples: [],
    builtin: true,
  });
  const TYPES = [
    type("int", "A whole number."),
    type("status", "The status of a job."),
    type("url", "An URL."),
  ];

  test.each<[string, string, string[]]>([
    ["empty query keeps all", "", ["int", "status", "url"]],
    ["matches the name", "URL", ["url"]],
    ["matches the description", "whole", ["int"]],
    ["no match", "nothing", []],
  ])("%s", (_, query, want) => {
    // Arrange
    const types = TYPES;
    // Act
    const got = selectTypes(types, query);
    // Assert
    expect(got.map((t) => t.name)).toEqual(want);
  });
});
