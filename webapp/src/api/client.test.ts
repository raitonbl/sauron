import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { type ApiClient, createApiClient, type FetchFn, isApiError } from "./client";
import { DecodeError } from "./decode";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/server/rest/testdata/golden");

interface Call {
  url: string;
  init: RequestInit | undefined;
}

interface Answer {
  status?: number;
  body?: string | null;
  headers?: Record<string, string>;
}

async function golden(file: string): Promise<string> {
  return Bun.file(join(GOLDEN, file)).text();
}

function fakeFetch(answer: Answer): { fetchFn: FetchFn; calls: Call[] } {
  const calls: Call[] = [];
  const fetchFn: FetchFn = async (url, init) => {
    calls.push({ url, init });
    return new Response(answer.body ?? null, {
      status: answer.status ?? 200,
      headers: answer.headers,
    });
  };
  return { fetchFn, calls };
}

function header(init: RequestInit | undefined, name: string): string | null {
  return new Headers(init?.headers).get(name);
}

async function rejection(promise: Promise<unknown>): Promise<unknown> {
  try {
    await promise;
  } catch (e) {
    return e;
  }
  throw new Error("expected a rejection");
}

describe("TestClientRequests", () => {
  interface Row {
    name: string;
    call: (c: ApiClient) => Promise<unknown>;
    answer: () => Promise<Answer>;
    method: string;
    url: string;
    headers?: Record<string, string>;
    body?: string;
    resolves?: unknown;
  }

  const ok = (file: string) => async (): Promise<Answer> => ({ body: await golden(file) });

  const rows: Row[] = [
    {
      name: "getInfo",
      call: (c) => c.getInfo(),
      answer: ok("info.json"),
      method: "GET",
      url: "/api/v1/info",
    },
    {
      name: "listConfiguration",
      call: (c) => c.listConfiguration(),
      answer: ok("configuration.json"),
      method: "GET",
      url: "/api/v1/configuration",
    },
    {
      name: "listPlugins",
      call: (c) => c.listPlugins(),
      answer: ok("plugin.json"),
      method: "GET",
      url: "/api/v1/plugin",
    },
    {
      name: "listProjects",
      call: (c) => c.listProjects(),
      answer: ok("project-list.json"),
      method: "GET",
      url: "/api/v1/project",
    },
    {
      name: "getProject escapes the name",
      call: (c) => c.getProject("a b"),
      answer: ok("project.json"),
      method: "GET",
      url: "/api/v1/project/a%20b",
    },
    {
      name: "addProject",
      call: (c) => c.addProject({ uri: "https://x/y.git", ref: "main", name: "y" }),
      answer: async () => ({ status: 201, body: await golden("project.json") }),
      method: "POST",
      url: "/api/v1/project",
      headers: { "Content-Type": "application/json" },
      body: '{"uri":"https://x/y.git","ref":"main","name":"y"}',
    },
    {
      name: "updateProject sends the ref only",
      call: (c) => c.updateProject("cli", "v2"),
      answer: ok("project.json"),
      method: "PATCH",
      url: "/api/v1/project/cli",
      headers: { "Content-Type": "application/json" },
      body: '{"ref":"v2"}',
    },
    {
      name: "removeProject resolves undefined on 204",
      call: (c) => c.removeProject("cli"),
      answer: async () => ({ status: 204 }),
      method: "DELETE",
      url: "/api/v1/project/cli",
      resolves: undefined,
    },
    {
      name: "fetchProject",
      call: (c) => c.fetchProject("cli"),
      answer: ok("project-fetch.json"),
      method: "POST",
      url: "/api/v1/project/cli/fetch",
      resolves: { commit: "0123abcdef0123abcdef0123abcdef0123abcdef" },
    },
    {
      name: "listProjectParameters names the commit and each scenario",
      call: (c) =>
        c.listProjectParameters("smoke tests", {
          commit: "4f2a",
          scenario: ["a.feature", "b.feature:It works"],
        }),
      answer: ok("project-parameter-list.json"),
      method: "GET",
      url: "/api/v1/project/smoke%20tests/parameter?commit=4f2a&scenario=a.feature&scenario=b.feature%3AIt+works",
    },
    {
      name: "listProjectParameters without a query",
      call: (c) => c.listProjectParameters("billing"),
      answer: ok("project-parameter-list.json"),
      method: "GET",
      url: "/api/v1/project/billing/parameter",
    },
    {
      name: "listProjectTypes names the commit",
      call: (c) => c.listProjectTypes("billing", "4f2a"),
      answer: ok("project-type-list.json"),
      method: "GET",
      url: "/api/v1/project/billing/type?commit=4f2a",
    },
    {
      name: "listProjectTypes without a commit",
      call: (c) => c.listProjectTypes("billing"),
      answer: ok("project-type-list.json"),
      method: "GET",
      url: "/api/v1/project/billing/type",
    },
    {
      name: "listPresets names the commit and each scenario",
      call: (c) => c.listPresets("billing", { commit: "4f2a", scenario: ["a.feature"] }),
      answer: ok("project-preset-list.json"),
      method: "GET",
      url: "/api/v1/project/billing/preset?commit=4f2a&scenario=a.feature",
    },
    {
      name: "listPresetScenarios names the preset and the limit",
      call: (c) => c.listPresetScenarios("billing", "staging", 5),
      answer: ok("project-preset-scenario-list.json"),
      method: "GET",
      url: "/api/v1/project/billing/preset/staging/scenario?limit=5",
    },
    {
      name: "createPreset sends its name and values",
      call: (c) => c.createPreset("billing", { name: "staging", values: { env: "staging" } }),
      answer: async () => ({ status: 201, body: await golden("project-preset.json") }),
      method: "POST",
      url: "/api/v1/project/billing/preset",
      headers: { "Content-Type": "application/json" },
      body: '{"name":"staging","values":{"env":"staging"}}',
    },
    {
      name: "updatePreset names the preset and sends the change",
      call: (c) => c.updatePreset("billing", "staging", { name: "stage" }),
      answer: ok("project-preset.json"),
      method: "PATCH",
      url: "/api/v1/project/billing/preset/staging",
      headers: { "Content-Type": "application/json" },
      body: '{"name":"stage"}',
    },
    {
      name: "removePreset resolves undefined on 204",
      call: (c) => c.removePreset("billing", "staging"),
      answer: async () => ({ status: 204 }),
      method: "DELETE",
      url: "/api/v1/project/billing/preset/staging",
      resolves: undefined,
    },
    {
      name: "readProjectFile",
      call: (c) => c.readProjectFile("billing", "a b.feature", "4f2a"),
      answer: ok("project-file.txt"),
      method: "GET",
      url: "/api/v1/project/billing/file?path=a+b.feature&commit=4f2a",
      resolves:
        'Feature: Deploy\n\n  Scenario: The pipeline passes\n    Given a pipeline for "{{ .Parameters.version }}"\n',
    },
    {
      name: "browseRepository posts the uri and the ref",
      call: (c) => c.browseRepository("https://x/y.git", "main"),
      answer: ok("repository-tree.json"),
      method: "POST",
      url: "/api/v1/repository/tree",
      headers: { "Content-Type": "application/json" },
      body: '{"uri":"https://x/y.git","ref":"main"}',
    },
    {
      name: "getVocabulary",
      call: (c) => c.getVocabulary(),
      answer: ok("vocabulary.json"),
      method: "GET",
      url: "/api/v1/vocabulary",
      headers: { Accept: "application/json" },
    },
    {
      name: "getVocabularyText yaml",
      call: (c) => c.getVocabularyText("yaml"),
      answer: async () => ({ body: "apiVersion: v1\n" }),
      method: "GET",
      url: "/api/v1/vocabulary",
      headers: { Accept: "application/yaml" },
      resolves: "apiVersion: v1\n",
    },
    {
      name: "validate",
      call: (c) => c.validate({ project: "billing", commit: "4f2a", scenario: ["a.feature"] }),
      answer: ok("validation-ok.json"),
      method: "POST",
      url: "/api/v1/validation",
      headers: { "Content-Type": "application/json" },
      body: '{"project":"billing","commit":"4f2a","scenario":["a.feature"]}',
    },
    {
      name: "listExecutions without limit",
      call: (c) => c.listExecutions(),
      answer: ok("execution-list.json"),
      method: "GET",
      url: "/api/v1/execution",
    },
    {
      name: "listExecutions of a project in some states",
      call: (c) => c.listExecutions({ project: "cli", state: ["STARTING", "RUNNING"] }),
      answer: ok("execution-list.json"),
      method: "GET",
      url: "/api/v1/execution?project=cli&state=STARTING&state=RUNNING",
    },
    {
      name: "createExecution",
      call: (c) => c.createExecution({ name: "n", project: "billing" }),
      answer: async () => ({ status: 201, body: await golden("execution.json") }),
      method: "POST",
      url: "/api/v1/execution",
      headers: { "Content-Type": "application/json" },
      body: '{"name":"n","project":"billing"}',
    },
    {
      name: "getExecution",
      call: (c) => c.getExecution("01A"),
      answer: ok("execution.json"),
      method: "GET",
      url: "/api/v1/execution/01A",
    },
    {
      name: "cancelExecution",
      call: (c) => c.cancelExecution("01A"),
      answer: ok("execution.json"),
      method: "PATCH",
      url: "/api/v1/execution/01A",
      headers: { "Content-Type": "application/json" },
      body: '{"state":"CANCELLING"}',
    },
    {
      name: "deleteExecution resolves undefined on 204",
      call: (c) => c.deleteExecution("01A"),
      answer: async () => ({ status: 204 }),
      method: "DELETE",
      url: "/api/v1/execution/01A",
      resolves: undefined,
    },
    {
      name: "listFeatures",
      call: (c) => c.listFeatures("01A"),
      answer: ok("feature-list.json"),
      method: "GET",
      url: "/api/v1/execution/01A/feature",
    },
    {
      name: "listScenarios with a query",
      call: (c) => c.listScenarios("01A", { featureId: "01F", state: "RUNNING" }),
      answer: ok("scenario-list.json"),
      method: "GET",
      url: "/api/v1/execution/01A/scenario?featureId=01F&state=RUNNING",
    },
    {
      name: "listScenarios without a query",
      call: (c) => c.listScenarios("01A"),
      answer: ok("scenario-list.json"),
      method: "GET",
      url: "/api/v1/execution/01A/scenario",
    },
    {
      name: "getScenario",
      call: (c) => c.getScenario("01A", "01S"),
      answer: ok("scenario.json"),
      method: "GET",
      url: "/api/v1/execution/01A/scenario/01S",
    },
    {
      name: "listLog",
      call: (c) => c.listLog("01A", "01S", 12, 1000),
      answer: ok("log.json"),
      method: "GET",
      url: "/api/v1/execution/01A/scenario/01S/log?offset=12&limit=1000",
    },
    {
      name: "getTrace",
      call: (c) => c.getTrace("01A", "01S"),
      answer: ok("trace.json"),
      method: "GET",
      url: "/api/v1/execution/01A/scenario/01S/trace",
    },
    {
      name: "path segments are encoded",
      call: (c) => c.getScenario("a/b", "c d"),
      answer: ok("scenario.json"),
      method: "GET",
      url: "/api/v1/execution/a%2Fb/scenario/c%20d",
    },
  ];

  test.each(rows)("$name", async (row) => {
    // Arrange
    const { fetchFn, calls } = fakeFetch(await row.answer());
    const client = createApiClient(fetchFn);

    // Act
    const result = await row.call(client);

    // Assert
    expect(calls).toHaveLength(1);
    const call = calls[0];
    expect(call?.url).toBe(row.url);
    expect(call?.init?.method ?? "GET").toBe(row.method);
    for (const [name, value] of Object.entries(row.headers ?? {})) {
      expect(header(call?.init, name)).toBe(value);
    }
    if (row.body === undefined) {
      expect(call?.init?.body ?? undefined).toBeUndefined();
      expect(header(call?.init, "Content-Type")).toBeNull();
    } else {
      expect(call?.init?.body).toBe(row.body);
    }
    if ("resolves" in row) {
      expect(result).toEqual(row.resolves);
    }
  });
});

describe("TestClientReadsTheHeaders", () => {
  interface ListRow {
    name: string;
    headers: Record<string, string>;
    want: { totalCount: number; resultCount: number; eventId?: string };
  }

  interface SnapshotRow {
    name: string;
    headers: Record<string, string>;
    want: string | undefined;
  }

  test.each<ListRow>([
    {
      name: "list with every header",
      headers: {
        "X-Total-Count": "27",
        "X-Result-Count": "27",
        "X-Event-Id": "01JE0000000000000000000009",
      },
      want: { totalCount: 27, resultCount: 27, eventId: "01JE0000000000000000000009" },
    },
    {
      name: "list without headers falls back to the items",
      headers: {},
      want: { totalCount: 27, resultCount: 27 },
    },
  ])("$name", async ({ headers, want }) => {
    // Arrange
    const { fetchFn } = fakeFetch({ body: await golden("scenario-list.json"), headers });
    const client = createApiClient(fetchFn);

    // Act
    const listed = await client.listScenarios("01A");

    // Assert
    expect(listed.items).toHaveLength(27);
    const { items: _, ...counts } = listed;
    expect(counts).toEqual(want);
  });

  test.each<SnapshotRow>([
    {
      name: "snapshot with X-Event-Id",
      headers: { "X-Event-Id": "01JE0000000000000000000009" },
      want: "01JE0000000000000000000009",
    },
    { name: "snapshot without X-Event-Id", headers: {}, want: undefined },
  ])("$name", async ({ headers, want }) => {
    // Arrange
    const { fetchFn } = fakeFetch({ body: await golden("execution.json"), headers });
    const client = createApiClient(fetchFn);

    // Act
    const snapshot = await client.getExecution("01A");

    // Assert
    expect(snapshot.eventId).toBe(want);
    expect(snapshot.value.name).toBe("Release check");
  });
});

describe("TestClientListProjectParametersAndTypes", () => {
  interface Row {
    name: string;
    golden: string;
    call: (
      c: ApiClient,
    ) => Promise<{ totalCount: number; resultCount: number; items: { name: string }[] }>;
    headers: Record<string, string>;
    want: { totalCount: number; resultCount: number; names: string[] };
  }

  test.each<Row>([
    {
      name: "parameters: the headers' counts",
      golden: "project-parameter-list.json",
      call: (c) => c.listProjectParameters("ci"),
      headers: { "X-Total-Count": "9", "X-Result-Count": "2" },
      want: { totalCount: 9, resultCount: 2, names: ["environment", "replicas"] },
    },
    {
      name: "parameters, no headers: the counts are the page's",
      golden: "project-parameter-list.json",
      call: (c) => c.listProjectParameters("ci"),
      headers: {},
      want: { totalCount: 2, resultCount: 2, names: ["environment", "replicas"] },
    },
    {
      name: "types: the headers' counts",
      golden: "project-type-list.json",
      call: (c) => c.listProjectTypes("ci"),
      headers: { "X-Total-Count": "5", "X-Result-Count": "2" },
      want: { totalCount: 5, resultCount: 2, names: ["version", "zone"] },
    },
    {
      name: "types, no headers: the counts are the page's",
      golden: "project-type-list.json",
      call: (c) => c.listProjectTypes("ci"),
      headers: {},
      want: { totalCount: 2, resultCount: 2, names: ["version", "zone"] },
    },
  ])("$name", async ({ golden: file, call, headers, want }) => {
    // Arrange
    const { fetchFn } = fakeFetch({ body: await golden(file), headers });
    const client = createApiClient(fetchFn);

    // Act
    const got = await call(client);

    // Assert
    expect({
      totalCount: got.totalCount,
      resultCount: got.resultCount,
      names: got.items.map((i) => i.name),
    }).toEqual(want);
  });
});

describe("TestClientListPresetsScenarioCount", () => {
  test.each<[string, Record<string, string>, number | undefined]>([
    ["the header's count of the selected scenarios", { "X-Scenario-Count": "27" }, 27],
    ["no header: no count", {}, undefined],
  ])("%s", async (_, headers, want) => {
    // Arrange
    const { fetchFn } = fakeFetch({ body: await golden("project-preset-list.json"), headers });

    // Act
    const got = await createApiClient(fetchFn).listPresets("ci");

    // Assert
    expect(got.scenarioCount).toBe(want);
  });
});

describe("TestClientErrors", () => {
  test.each([
    {
      name: "409 EXECUTION_NAME_TAKEN",
      answer: async (): Promise<Answer> => ({
        status: 409,
        body: await golden("error/EXECUTION_NAME_TAKEN.json"),
      }),
      check: (e: unknown) => {
        expect(isApiError(e, "EXECUTION_NAME_TAKEN")).toBe(true);
        expect(isApiError(e, "NOT_FOUND")).toBe(false);
        expect(isApiError(e) && e.status).toBe(409);
      },
    },
    {
      name: "400 INVALID_REQUEST keeps detail and validation",
      answer: async (): Promise<Answer> => ({
        status: 400,
        body: await golden("error/INVALID_REQUEST.json"),
      }),
      check: (e: unknown) => {
        expect(isApiError(e, "INVALID_REQUEST")).toBe(true);
        if (!isApiError(e)) throw new Error("not an ApiError");
        expect(e.body.detail).toHaveLength(3);
        expect(e.body.validation?.state).toBe("INVALID");
      },
    },
    {
      name: "502 with an HTML body is INTERNAL",
      answer: async (): Promise<Answer> => ({ status: 502, body: "<html></html>" }),
      check: (e: unknown) => {
        if (!isApiError(e)) throw new Error("not an ApiError");
        expect(e.status).toBe(502);
        expect(e.body.code).toBe("INTERNAL");
        expect(e.body.reason).toStartWith("502");
      },
    },
    {
      name: "502 with an empty body is INTERNAL",
      answer: async (): Promise<Answer> => ({ status: 502 }),
      check: (e: unknown) => {
        expect(isApiError(e, "INTERNAL")).toBe(true);
      },
    },
    {
      name: "200 whose body fails its decoder is a DecodeError",
      answer: async (): Promise<Answer> => ({ body: '{"name":"x"}' }),
      check: (e: unknown) => {
        expect(e).toBeInstanceOf(DecodeError);
        expect(isApiError(e)).toBe(false);
      },
    },
  ])("$name", async ({ answer, check }) => {
    // Arrange
    const { fetchFn } = fakeFetch(await answer());
    const client = createApiClient(fetchFn);

    // Act
    const e = await rejection(client.getExecution("01A"));

    // Assert
    check(e);
  });
});
