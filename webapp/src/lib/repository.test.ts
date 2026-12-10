import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { ApiError } from "../api/client";
import { decodeApiErrorBody } from "../api/decoders";
import type { RepositoryFolder } from "../api/types";
import {
  type FolderNode,
  foldersToProjects,
  folderTree,
  gitFailureText,
  repositoryHost,
  repositoryLabel,
} from "./repository";

const folder = (path: string, index = false): RepositoryFolder => ({
  path,
  numberOfFeatures: 0,
  index,
});

// A node as "path" or "path*" for a project, then its children.
const drawn = (nodes: readonly FolderNode[]): unknown[] =>
  nodes.map((n) => [`${n.path}${n.project === undefined ? "" : "*"}`, n.name, drawn(n.children)]);

describe("TestFolderTree", () => {
  test.each<{ name: string; folders: RepositoryFolder[]; want: unknown[] }>([
    { name: "a root that is no project is no node", folders: [folder("")], want: [] },
    {
      name: "a root that is a project comes first",
      folders: [folder("docs"), folder("", true)],
      want: [
        ["*", "", []],
        ["docs", "docs", []],
      ],
    },
    {
      name: "folders nest by their path, in the order given",
      folders: [folder(".github"), folder("ci"), folder("ci/features", true), folder("cmd")],
      want: [
        [".github", ".github", []],
        ["ci", "ci", [["ci/features*", "features", []]]],
        ["cmd", "cmd", []],
      ],
    },
    {
      name: "a parent the list leaves out is still a node",
      folders: [folder("a/b/c", true)],
      want: [["a", "a", [["a/b", "b", [["a/b/c*", "c", []]]]]]],
    },
  ])("$name", ({ folders, want }) => {
    // Arrange (in the row)

    // Act
    const got = drawn(folderTree(folders));

    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestFoldersToProjects", () => {
  test.each<{ name: string; folders: RepositoryFolder[]; want: string[] }>([
    { name: "no project", folders: [folder("ci"), folder("ci/x")], want: [] },
    { name: "a project at the top", folders: [folder("features", true)], want: [] },
    {
      name: "every folder above a project",
      folders: [folder("a/b/c", true), folder("docs"), folder("a/d", true)],
      want: ["a", "a/b"],
    },
  ])("$name", ({ folders, want }) => {
    // Arrange (in the row)

    // Act
    const got = [...foldersToProjects(folders)].sort();

    // Assert
    expect(got).toEqual(want);
  });
});

describe("TestRepositoryHost", () => {
  test.each<{ uri: string; want: string | undefined }>([
    { uri: "https://github.com/RaitonBL/cli.git", want: "github.com" },
    { uri: "https://user:token@git.example:8443/acme/ci.git", want: "git.example" },
    { uri: "git@github.com:RaitonBL/cli.git", want: "github.com" },
    { uri: "ssh://git@git.example/acme/ci.git", want: "git.example" },
    { uri: "/srv/git/ci.git", want: undefined },
    { uri: "file:///srv/git/ci.git", want: undefined },
  ])("$uri", ({ uri, want }) => {
    // Arrange (in the row)

    // Act
    const got = repositoryHost(uri);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestRepositoryLabel", () => {
  test.each<{ uri: string; want: string }>([
    { uri: "https://github.com/RaitonBL/cli.git", want: "RaitonBL/cli" },
    { uri: "git@github.com:RaitonBL/cli.git", want: "RaitonBL/cli" },
    { uri: " https://git.example/acme/ci/ ", want: "acme/ci" },
    { uri: "/srv/ci.git", want: "srv/ci" },
  ])("$uri", ({ uri, want }) => {
    // Arrange (in the row)

    // Act
    const got = repositoryLabel(uri);

    // Assert
    expect(got).toBe(want);
  });
});

describe("TestGitFailureText", async () => {
  const body = decodeApiErrorBody(await golden("error/GIT_FAILED.json"));
  const missing = decodeApiErrorBody(await golden("error/NOT_FOUND.json"));
  test.each<{ name: string; error: unknown; want: string | undefined }>([
    {
      name: "no cause: git's own words",
      error: new ApiError(400, body),
      want: "git: fatal: repository 'https://git.example/acme/ci.git/' not found",
    },
    {
      name: "OTHER: git's own words",
      error: new ApiError(400, { ...body, cause: "OTHER" }),
      want: "git: fatal: repository 'https://git.example/acme/ci.git/' not found",
    },
    {
      name: "AUTH",
      error: new ApiError(400, { ...body, cause: "AUTH" }),
      want: "the repository refused the Git credentials of this machine. Check that this machine can read the repository, then fetch again. Nothing is entered here.",
    },
    {
      name: "NOT_FOUND",
      error: new ApiError(400, { ...body, cause: "NOT_FOUND" }),
      want: "no repository is at this URI. Check the URI, then fetch again.",
    },
    {
      name: "NETWORK",
      error: new ApiError(400, { ...body, cause: "NETWORK" }),
      want: "the repository's host could not be reached, or did not answer in time. Check the connection, then fetch again.",
    },
    {
      name: "REF",
      error: new ApiError(400, { ...body, cause: "REF" }),
      want: "the repository has no such branch, tag or commit. Check the ref, then fetch again.",
    },
    { name: "another refusal", error: new ApiError(404, missing), want: undefined },
    { name: "no answer at all", error: new Error("offline"), want: undefined },
  ])("$name", ({ error, want }) => {
    // Arrange (in the row)

    // Act
    const got = gitFailureText(error);

    // Assert
    expect(got).toBe(want);
  });
});
