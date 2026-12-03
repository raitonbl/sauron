import { describe, expect, mock, test } from "bun:test";
import type { ApiClient } from "./client";
import { openProject, validate } from "./open-project";
import type { Validation } from "./types";

const validation: Validation = { state: "OK" };

function clientWith(commit: string | undefined): { client: ApiClient; calls: string[] } {
  const calls: string[] = [];
  const client = {
    fetchProject: mock(async () => {
      calls.push("fetch");
      return commit === undefined ? {} : { commit };
    }),
    validate: mock(async (body: unknown) => {
      calls.push(`validate ${JSON.stringify(body)}`);
      return validation;
    }),
  } as unknown as ApiClient;
  return { client, calls };
}

describe("TestOpenProject", () => {
  test.each<{ name: string; commit: string | undefined; scenario: string[]; want: string[] }>([
    {
      name: "a Git project: validated at the commit the fetch gave",
      commit: "4f2a",
      scenario: [],
      want: ["fetch", 'validate {"project":"ci","commit":"4f2a"}'],
    },
    {
      name: "a local project: no commit",
      commit: undefined,
      scenario: [],
      want: ["fetch", 'validate {"project":"ci"}'],
    },
    {
      name: "a selection is sent",
      commit: "4f2a",
      scenario: ["a.feature"],
      want: ["fetch", 'validate {"project":"ci","commit":"4f2a","scenario":["a.feature"]}'],
    },
  ])("$name", async ({ commit, scenario, want }) => {
    // Arrange
    const { client, calls } = clientWith(commit);

    // Act
    const opened = await openProject(client, "ci", scenario);

    // Assert
    expect(calls).toEqual(want);
    expect(opened.commit).toBe(commit);
    expect(opened.validation).toBe(validation);
    expect(opened.fetchedAt).toBeGreaterThan(0);
  });
});

describe("TestValidate", () => {
  test.each<[string]>([["validates at the commit without fetching"]])("%s", async () => {
    // Arrange
    const { client, calls } = clientWith("x");

    // Act
    await validate(client, "ci", "4f2a", ["a.feature:It works"]);

    // Assert
    expect(calls).toEqual([
      'validate {"project":"ci","commit":"4f2a","scenario":["a.feature:It works"]}',
    ]);
  });
});
