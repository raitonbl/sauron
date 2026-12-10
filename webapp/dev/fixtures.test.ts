import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { FIXTURE_EVENT_ID, fixtureEventStream, fixtureResponse, GOLDEN_DIR } from "./fixtures";

const read = (file: string): Promise<unknown> => Bun.file(join(GOLDEN_DIR, file)).json();

const API = "http://127.0.0.1:3000/api/v1";
const EXECUTION_ID = "01M8GP3TQRW088ZJQAN1ZWNZ86";
const FAILED_SCENARIO_ID = "01M8GP3WPB4Q2CE1D33DD7Z4HR";

interface Message {
  id?: string;
  event?: string;
  data?: string;
  comment?: string;
}

function parseMessages(text: string): Message[] {
  return text
    .split("\n\n")
    .filter((block) => block !== "")
    .map((block) => {
      const message: Message = {};
      for (const line of block.split("\n")) {
        if (line.startsWith(":")) message.comment = line.slice(1).trim();
        else {
          const at = line.indexOf(": ");
          const field = line.slice(0, at) as "id" | "event" | "data";
          message[field] = line.slice(at + 2);
        }
      }
      return message;
    });
}

// Reads until the first comment, which follows the last event.
async function readUntilComment(stream: ReadableStream<Uint8Array>): Promise<Message[]> {
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  let text = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    text += decoder.decode(value);
    if (parseMessages(text).some((m) => m.comment !== undefined)) break;
  }
  await reader.cancel();
  return parseMessages(text);
}

describe("TestFixtureResponse", () => {
  interface Row {
    name: string;
    request: () => Request;
    status: number;
    headers?: Record<string, string>;
    body?: (response: Response) => Promise<void>;
  }

  const rows: Row[] = [
    {
      name: "execution list: the fixture, its count and an event id",
      request: () => new Request(`${API}/execution`),
      status: 200,
      headers: { "X-Total-Count": "7", "X-Result-Count": "7", "X-Event-Id": FIXTURE_EVENT_ID },
      body: async (r) => expect(await r.json()).toEqual(await read("execution-list.json")),
    },
    {
      name: "project list: the fixture, counted, with an event id",
      request: () => new Request(`${API}/project`),
      status: 200,
      headers: { "X-Total-Count": "2", "X-Result-Count": "2", "X-Event-Id": FIXTURE_EVENT_ID },
      body: async (r) => expect(await r.json()).toEqual(await read("project-list.json")),
    },
    {
      name: "project: the fixture",
      request: () => new Request(`${API}/project/ci`),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("project.json")),
    },
    {
      name: "add a project: 201 with a Location",
      request: () =>
        new Request(`${API}/project`, { method: "POST", body: JSON.stringify({ name: "ci" }) }),
      status: 201,
      headers: { Location: "/api/v1/project/ci" },
      body: async (r) => expect(await r.json()).toEqual(await read("project.json")),
    },
    {
      name: "add a project named taken: 409",
      request: () =>
        new Request(`${API}/project`, { method: "POST", body: JSON.stringify({ name: "taken" }) }),
      status: 409,
      body: async (r) =>
        expect(await r.json()).toEqual(await read("error/PROJECT_NAME_TAKEN.json")),
    },
    {
      name: "update a project: the fixture",
      request: () =>
        new Request(`${API}/project/ci`, { method: "PATCH", body: JSON.stringify({ ref: "v2" }) }),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("project.json")),
    },
    {
      name: "remove a project: 204",
      request: () => new Request(`${API}/project/ci`, { method: "DELETE" }),
      status: 204,
    },
    {
      name: "fetch a project: the commit",
      request: () => new Request(`${API}/project/ci/fetch`, { method: "POST" }),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("project-fetch.json")),
    },
    {
      name: "project parameters: the fixture, counted",
      request: () => new Request(`${API}/project/ci/parameter`),
      status: 200,
      headers: { "X-Total-Count": "2", "X-Result-Count": "2" },
      body: async (r) => expect(await r.json()).toEqual(await read("project-parameter-list.json")),
    },
    {
      name: "project presets: the fixture, counted",
      request: () => new Request(`${API}/project/ci/preset`),
      status: 200,
      headers: { "X-Total-Count": "2", "X-Result-Count": "2", "X-Scenario-Count": "27" },
      body: async (r) => expect(await r.json()).toEqual(await read("project-preset-list.json")),
    },
    {
      name: "a preset's scenarios: the fixture, counted",
      request: () => new Request(`${API}/project/ci/preset/staging/scenario`),
      status: 200,
      body: async (r) =>
        expect(await r.json()).toEqual(await read("project-preset-scenario-list.json")),
    },
    {
      name: "create a preset: 201, the fixture and its Location",
      request: () =>
        new Request(`${API}/project/ci/preset`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name: "staging" }),
        }),
      status: 201,
      headers: { Location: "/api/v1/project/features/preset/staging" },
      body: async (r) => expect(await r.json()).toEqual(await read("project-preset.json")),
    },
    {
      name: "change a preset: the fixture",
      request: () =>
        new Request(`${API}/project/ci/preset/staging`, {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name: "stage" }),
        }),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("project-preset.json")),
    },
    {
      name: "remove a preset: 204",
      request: () => new Request(`${API}/project/ci/preset/staging`, { method: "DELETE" }),
      status: 204,
    },
    {
      name: "project types: the fixture, counted",
      request: () => new Request(`${API}/project/ci/type`),
      status: 200,
      headers: { "X-Total-Count": "2", "X-Result-Count": "2" },
      body: async (r) => expect(await r.json()).toEqual(await read("project-type-list.json")),
    },
    {
      name: "project file: the text fixture",
      request: () => new Request(`${API}/project/ci/file?path=deploy.feature`),
      status: 200,
      headers: { "Content-Type": "text/plain; charset=utf-8" },
      body: async (r) =>
        expect(await r.text()).toBe(await Bun.file(join(GOLDEN_DIR, "project-file.txt")).text()),
    },
    {
      name: "project file: the index and the values are read too",
      request: () => new Request(`${API}/project/ci/file?path=values.yaml`),
      status: 200,
    },
    {
      name: "project file: a preset file is read too",
      request: () => new Request(`${API}/project/ci/file?path=staging.preset.yaml`),
      status: 200,
    },
    {
      name: "project file: a path that is no file of a run is refused",
      request: () => new Request(`${API}/project/ci/file?path=notes.txt`),
      status: 400,
    },
    {
      name: "project file: a large one is too large",
      request: () => new Request(`${API}/project/ci/file?path=large.feature`),
      status: 413,
    },
    {
      name: "repository tree: the fixture",
      request: () =>
        new Request(`${API}/repository/tree`, {
          method: "POST",
          body: JSON.stringify({ uri: "https://git.example/acme/ci.git", ref: "main" }),
        }),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("repository-tree.json")),
    },
    {
      name: "repository tree of a repository named missing: GIT_FAILED",
      request: () =>
        new Request(`${API}/repository/tree`, {
          method: "POST",
          body: JSON.stringify({ uri: "https://git.example/missing.git" }),
        }),
      status: 400,
      body: async (r) => expect(await r.json()).toEqual(await read("error/GIT_FAILED.json")),
    },
    {
      name: "scenario list by state: only that state, counted",
      request: () => new Request(`${API}/execution/${EXECUTION_ID}/scenario?state=RUNNING`),
      status: 200,
      headers: { "X-Result-Count": "3" },
      body: async (r) => {
        const items = (await r.json()) as { state: string }[];
        expect(items.map((s) => s.state)).toEqual(["RUNNING", "RUNNING", "RUNNING"]);
      },
    },
    {
      name: "log page: offset and limit applied, total is every line",
      request: () =>
        new Request(`${API}/execution/${EXECUTION_ID}/scenario/x/log?offset=10&limit=1`),
      status: 200,
      headers: { "X-Total-Count": "12", "X-Result-Count": "1" },
      body: async (r) => {
        const all = (await read("log.json")) as unknown[];
        expect(await r.json()).toEqual([all[10]]);
      },
    },
    {
      name: "scenario: the failed fixture for its id",
      request: () => new Request(`${API}/execution/${EXECUTION_ID}/scenario/${FAILED_SCENARIO_ID}`),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("scenario-failed.json")),
    },
    {
      name: "scenario: the running fixture for any other id",
      request: () => new Request(`${API}/execution/${EXECUTION_ID}/scenario/other`),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("scenario.json")),
    },
    {
      name: "validation of a project named invalid: INVALID",
      request: () =>
        new Request(`${API}/validation`, {
          method: "POST",
          body: JSON.stringify({ project: "invalid" }),
        }),
      status: 200,
      body: async (r) => expect(((await r.json()) as { state: string }).state).toBe("INVALID"),
    },
    {
      name: "validation of a project named missing: PATH_NOT_FOUND",
      request: () =>
        new Request(`${API}/validation`, {
          method: "POST",
          body: JSON.stringify({ project: "missing" }),
        }),
      status: 400,
      body: async (r) => expect(await r.json()).toEqual(await read("error/PATH_NOT_FOUND.json")),
    },
    {
      name: "validation of any other project: VALID",
      request: () =>
        new Request(`${API}/validation`, {
          method: "POST",
          body: JSON.stringify({ project: "x" }),
        }),
      status: 200,
      body: async (r) => expect(await r.json()).toEqual(await read("validation-ok.json")),
    },
    {
      name: "create with the name taken: 400 with three details",
      request: () =>
        new Request(`${API}/execution`, {
          method: "POST",
          body: JSON.stringify({ name: "taken", project: "x" }),
        }),
      status: 400,
      body: async (r) => expect(((await r.json()) as { detail: unknown[] }).detail).toHaveLength(3),
    },
    {
      name: "create: 201 with a Location",
      request: () =>
        new Request(`${API}/execution`, {
          method: "POST",
          body: JSON.stringify({ name: "Release check", project: "x" }),
        }),
      status: 201,
      headers: { Location: `/api/v1/execution/${EXECUTION_ID}` },
      body: async (r) => expect(await r.json()).toEqual(await read("execution.json")),
    },
    {
      name: "stop: the execution as CANCELLING",
      request: () =>
        new Request(`${API}/execution/${EXECUTION_ID}`, {
          method: "PATCH",
          body: JSON.stringify({ state: "CANCELLING" }),
        }),
      status: 200,
      body: async (r) => expect(((await r.json()) as { state: string }).state).toBe("CANCELLING"),
    },
    {
      name: "delete: 204",
      request: () => new Request(`${API}/execution/${EXECUTION_ID}`, { method: "DELETE" }),
      status: 204,
    },
    {
      name: "unknown execution: 404",
      request: () => new Request(`${API}/execution/unknown`),
      status: 404,
      body: async (r) => expect(await r.json()).toEqual(await read("error/NOT_FOUND.json")),
    },
    {
      name: "vocabulary as YAML",
      request: () => new Request(`${API}/vocabulary`, { headers: { Accept: "application/yaml" } }),
      status: 200,
      headers: { "Content-Type": "application/yaml" },
      body: async (r) =>
        expect(Bun.YAML.parse(await r.text())).toEqual(await read("vocabulary.json")),
    },
    {
      name: "event stream",
      request: () => new Request(`${API}/event`),
      status: 200,
      headers: { "Content-Type": "text/event-stream" },
      body: async (r) => r.body?.cancel(),
    },
  ];

  test.each(rows)("$name", async (row) => {
    // Arrange
    const request = row.request();

    // Act
    const response = await fixtureResponse(request, read);

    // Assert
    expect(response).toBeDefined();
    if (response === undefined) return;
    expect(response.status).toBe(row.status);
    for (const [name, value] of Object.entries(row.headers ?? {})) {
      expect(response.headers.get(name)).toBe(value);
    }
    await row.body?.(response);
  });

  test.each([["/index.html"], ["/execution/x"]])("non-API path %s: undefined", async (path) => {
    // Arrange
    const request = new Request(`http://127.0.0.1:3000${path}`);

    // Act
    const response = await fixtureResponse(request, read);

    // Assert
    expect(response).toBeUndefined();
  });
});

describe("TestFixtureEventStream", () => {
  interface Row {
    name: string;
    executionId: string | undefined;
    events: string[];
  }

  const rows: Row[] = [
    {
      name: "without an execution id: the execution events",
      executionId: undefined,
      events: [
        "ExecutionCreateEvent",
        "ExecutionStateChangeEvent",
        "ExecutionAttributeValueChangeEvent",
        "ExecutionDeleteEvent",
      ],
    },
    {
      name: "with an execution id: no attribute counts, the scenario events",
      executionId: EXECUTION_ID,
      events: [
        "ExecutionCreateEvent",
        "ExecutionStateChangeEvent",
        "ExecutionDeleteEvent",
        "ScenarioStateChangeEvent",
        "ScenarioAttributeValueChangeEvent",
      ],
    },
  ];

  test.each(rows)("$name", async (row) => {
    // Arrange
    const stream = fixtureEventStream(read, row.executionId, 0);

    // Act
    const messages = await readUntilComment(stream);

    // Assert
    const events = messages.filter((m) => m.comment === undefined);
    expect(events.map((m) => m.event)).toEqual(row.events);
    for (const m of events) {
      const envelope = JSON.parse(m.data ?? "") as { eventId: string; eventType: string };
      expect(m.id).toBe(envelope.eventId);
      expect(m.event).toBe(envelope.eventType);
    }
    expect(messages.at(-1)?.comment).toBe("keep-alive");
  });
});
