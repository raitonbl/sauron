import type { ApiClient } from "./client";
import type { Validation, ValidationFeature } from "./types";

export interface OpenedProject {
  // The commit a Git project is pinned at; a local project has none.
  commit?: string;
  validation: Validation;
  // Date.now() when the fetch answered.
  fetchedAt: number;
}

// Fetches the project at its ref, then validates it at the commit that gave: every request that
// follows names that commit, so what the user saw is what runs.
export async function openProject(
  client: ApiClient,
  project: string,
  scenario: readonly string[] = [],
): Promise<OpenedProject> {
  const { commit } = await client.fetchProject(project);
  const fetchedAt = Date.now();
  return {
    ...(commit === undefined ? {} : { commit }),
    validation: await validate(client, project, commit, scenario),
    fetchedAt,
  };
}

// Validates again at the same commit, as the selection stands.
export function validate(
  client: ApiClient,
  project: string,
  commit: string | undefined,
  scenario: readonly string[] = [],
): Promise<Validation> {
  return client.validate({
    project,
    ...(commit === undefined ? {} : { commit }),
    ...(scenario.length > 0 ? { scenario: [...scenario] } : {}),
  });
}

// Each feature file's text, by path; a file that does not read is left out.
export async function readFeatureFiles(
  client: ApiClient,
  project: string,
  commit: string | undefined,
  features: readonly ValidationFeature[],
): Promise<ReadonlyMap<string, string>> {
  const read = await Promise.all(
    features.map((f) =>
      client.readProjectFile(project, f.path, commit).then(
        (text): [string, string] | undefined => [f.path, text],
        () => undefined,
      ),
    ),
  );
  return new Map(read.filter((r) => r !== undefined));
}
