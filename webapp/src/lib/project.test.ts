import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { ApiError } from "../api/client";
import { arr } from "../api/decode";
import { decodeProject, decodeProjectItem, decodeProjectParameter } from "../api/decoders";
import type { Entry } from "../api/types";
import {
  fieldErrorsOf,
  filterProjects,
  folderLabel,
  homeHeading,
  projectFolders,
  projectLocation,
  retention,
  sourceText,
  tagsOf,
  valueChanges,
} from "./project";

const GIT_PROJECT = decodeProject(await golden("project.json"));
const PROJECT_LIST = arr(decodeProjectItem)(await golden("project-list.json"));
const PARAMETERS = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
const LOCAL_PROJECT = PROJECT_LIST.filter((p) => p.kind === "local")[0] ?? GIT_PROJECT;

describe("TestProjectLocation", () => {
  test.each([
    {
      name: "a Git project at its ref",
      project: GIT_PROJECT,
      commit: undefined,
      want: "git::https://git.example/acme/ci.git//features?ref=main",
    },
    {
      name: "a Git project at the commit its execution ran",
      project: GIT_PROJECT,
      commit: "4f2a9c1",
      want: "git::https://git.example/acme/ci.git//features?ref=4f2a9c1",
    },
    {
      name: "a Git project at the repository's root",
      project: { ...GIT_PROJECT, subPath: undefined },
      commit: undefined,
      want: "git::https://git.example/acme/ci.git?ref=main",
    },
    {
      name: "a local project is its folder",
      project: LOCAL_PROJECT,
      commit: "x",
      want: LOCAL_PROJECT.path,
    },
  ])("$name", ({ project, commit, want }) => {
    // Arrange (in the row)

    // Act
    const got = projectLocation(project, commit);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestSourceText", () => {
  test.each([
    {
      name: "Git: uri, ref and sub-path",
      project: GIT_PROJECT,
      want: "https://git.example/acme/ci.git · main · features",
    },
    {
      name: "Git without a sub-path",
      project: { ...GIT_PROJECT, subPath: undefined },
      want: "https://git.example/acme/ci.git · main",
    },
    { name: "local: its folder", project: LOCAL_PROJECT, want: LOCAL_PROJECT.path },
  ])("$name", ({ project, want }) => {
    // Arrange (in the row)

    // Act
    const got = sourceText(project);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestFilterProjects", () => {
  test.each<{ name: string; query: string; tag: string | undefined; want: string[] }>([
    { name: "no filter keeps all", query: "", tag: undefined, want: ["ci", "features"] },
    { name: "a name", query: "FEAT", tag: undefined, want: ["features"] },
    { name: "a description", query: "acme", tag: undefined, want: ["ci"] },
    { name: "a tag", query: "", tag: "release", want: ["ci"] },
    { name: "a tag no project has", query: "", tag: "nope", want: [] },
    { name: "both", query: "feat", tag: "release", want: [] },
  ])("$name", ({ query, tag, want }) => {
    // Arrange (in the row)

    // Act
    const got = filterProjects(PROJECT_LIST, query, tag).map((p) => p.name);

    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestHomeHeading", () => {
  test.each([
    {
      projects: 0,
      running: 0,
      want: {
        title: "No projects",
        line: "Add a Git project, or put a folder with an index file in Sauron's home.",
      },
    },
    {
      projects: 1,
      running: 0,
      want: {
        title: "1 project",
        line: "Nothing is running. Open a project to run it or to see its history.",
      },
    },
    {
      projects: 14,
      running: 1,
      want: {
        title: "14 projects",
        line: "1 execution running now. Open a project to run it or to see its history.",
      },
    },
    {
      projects: 14,
      running: 2,
      want: {
        title: "14 projects",
        line: "2 executions running now. Open a project to run it or to see its history.",
      },
    },
  ])("$projects projects, $running running", ({ projects, running, want }) => {
    // Arrange (in the row)

    // Act
    const got = homeHeading(projects, running);

    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestRetention", () => {
  const entries = (...e: Entry[]): Entry[] => e;
  test.each([
    {
      name: "both keys",
      given: entries(
        { key: "web.execution_cache.number_of_records", value: 10 },
        { key: "web.execution_cache.maximum_duration", value: "72h0m0s" },
      ),
      want: { records: 10, duration: "72h0m0s" },
    },
    { name: "none", given: entries({ key: "web.port", value: 7878 }), want: {} },
    {
      name: "a value of the wrong type is ignored",
      given: entries({ key: "web.execution_cache.number_of_records", value: "ten" }),
      want: {},
    },
  ])("$name", ({ given, want }) => {
    // Arrange (in the row)

    // Act
    const got = retention(given);

    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestTagsOf", () => {
  test.each<{ given: string; want: string[] }>([
    { given: "", want: [] },
    { given: "release, cli,nightly", want: ["release", "cli", "nightly"] },
    { given: " Release ,, CLI ,", want: ["release", "cli"] },
  ])("$given", ({ given, want }) => {
    // Arrange (in the row)

    // Act
    const got = tagsOf(given);

    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestProjectFolders", () => {
  test.each<[string]>([["only the folders that hold an index file, in their order"]])("%s", () => {
    // Arrange
    const folder = [
      { path: "", numberOfFeatures: 0, index: false },
      { path: "ci/features", numberOfFeatures: 5, index: true },
      { path: "ci/smoke", numberOfFeatures: 1, index: true },
      { path: "docs", numberOfFeatures: 0, index: false },
    ];

    // Act
    const got = projectFolders({ commit: "x", folder }).map((f) => f.path);

    // Assert
    expect(got).toEqual(["ci/features", "ci/smoke"]);
  });

  test.each([
    { path: "", want: "the repository's root" },
    { path: "ci/features", want: "ci/features" },
  ])("a folder labelled $want", ({ path, want }) => {
    // Arrange (in the row)

    // Act
    const got = folderLabel(path);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestFieldErrorsOf", () => {
  const refused = new ApiError(400, {
    code: "INVALID_REQUEST",
    reason: "the values cannot be saved",
    detail: [
      { field: "name", code: "INVALID_REQUEST", reason: "is required" },
      { field: "name", code: "INVALID_REQUEST", reason: "is too long" },
      { field: "values.replicas", code: "INVALID_REQUEST", reason: "is at most 5" },
    ],
  });
  test.each<{ name: string; error: unknown; prefix?: string; want: Record<string, string[]> }>([
    { name: "not an API error: none", error: new Error("offline"), want: {} },
    {
      name: "every reason kept, by the field named",
      error: refused,
      want: { name: ["is required", "is too long"], "values.replicas": ["is at most 5"] },
    },
    {
      name: "with a prefix: only the fields under it, the prefix stripped",
      error: refused,
      prefix: "values.",
      want: { replicas: ["is at most 5"] },
    },
  ])("$name", ({ error, prefix, want }) => {
    // Arrange (in the row)

    // Act
    const got = fieldErrorsOf(error, prefix);

    // Assert
    expect({ ...got }).toEqual(want);
    expect(got.constructor).toBeUndefined();
  });
});

describe("TestValueChanges", () => {
  const saved = PARAMETERS.map((p) => (p.name === "environment" ? { ...p, value: "staging" } : p));
  test.each<{ name: string; drafts: Record<string, string>; want: Record<string, string | null> }>([
    { name: "nothing edited: nothing sent", drafts: {}, want: {} },
    {
      name: "the saved value typed again: nothing sent",
      drafts: { environment: " staging " },
      want: {},
    },
    { name: "a value typed is sent trimmed", drafts: { replicas: " 3 " }, want: { replicas: "3" } },
    {
      name: "a saved value emptied is null",
      drafts: { environment: "" },
      want: { environment: null },
    },
  ])("$name", ({ drafts, want }) => {
    // Arrange (in the row)

    // Act
    const got = valueChanges(saved, drafts);

    // Assert
    expect(got).toEqual(want);
  });
});
