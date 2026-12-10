import { join } from "node:path";
import { EVENT_TYPES } from "../src/api/types";

export const GOLDEN_DIR: string = join(
  import.meta.dir,
  "../../cli/internal/console/server/rest/testdata/golden",
);
export const FIXTURE_EVENT_ID = "01JE0000000000000000000000";

type Read = (file: string) => Promise<unknown>;

const API = "/api/v1";
const KEEP_ALIVE_MS = 15_000;
const FAILED_SCENARIO_FIXTURE = "scenario-failed.json";

// Answers /api/v1 from the golden fixtures; undefined for any path outside it.
export async function fixtureResponse(request: Request, read: Read): Promise<Response | undefined> {
  const url = new URL(request.url);
  if (url.pathname !== API && !url.pathname.startsWith(`${API}/`)) return undefined;
  const segments = url.pathname.slice(API.length).split("/").filter(Boolean);
  if (segments.includes("unknown")) return error(read, 404, "NOT_FOUND");
  const route = `${request.method} ${segments.map((s, i) => (isIdAt(segments, i) ? "{}" : s)).join("/")}`;
  const query = url.searchParams;

  switch (route) {
    case "GET info":
      return state(await read("info.json"));
    case "GET configuration":
      return list(await read("configuration.json"), query);
    case "GET plugin":
      return list(await read("plugin.json"), query);
    case "GET project":
      return list(await read("project-list.json"), query);
    case "POST project":
      return addProject(request, read);
    case "GET project/{}":
    case "PATCH project/{}":
      return json(await read("project.json"));
    case "DELETE project/{}":
      return new Response(null, { status: 204 });
    case "POST project/{}/fetch":
      return json(await read("project-fetch.json"));
    case "GET project/{}/parameter":
      return list(await read("project-parameter-list.json"), query);
    case "GET project/{}/preset":
      return list(await read("project-preset-list.json"), query, [], { "X-Scenario-Count": "27" });
    case "GET project/{}/preset/{}/scenario":
      return list(await read("project-preset-scenario-list.json"), query);
    case "POST project/{}/preset": {
      const preset = asObject(await read("project-preset.json"));
      return json(preset, 201, { Location: String(preset.href) });
    }
    case "PATCH project/{}/preset/{}":
      return json(await read("project-preset.json"));
    case "DELETE project/{}/preset/{}":
      return new Response(null, { status: 204 });
    case "GET project/{}/type":
      return list(await read("project-type-list.json"), query);
    case "GET project/{}/file":
      return projectFile(query.get("path") ?? "", read);
    case "POST repository/tree":
      return repositoryTree(request, read);
    case "GET vocabulary":
      return vocabulary(request, await read("vocabulary.json"));
    case "POST validation":
      return validation(request, read);
    case "GET execution":
      return list(await read("execution-list.json"), query, ["state"]);
    case "POST execution":
      return create(request, read);
    case "GET execution/{}":
      return state(await read("execution.json"));
    case "PATCH execution/{}":
      return json({ ...asObject(await read("execution.json")), state: "CANCELLING" });
    case "DELETE execution/{}":
      return new Response(null, { status: 204 });
    case "GET execution/{}/feature":
      return list(await read("feature-list.json"), query);
    case "GET execution/{}/scenario":
      return list(await read("scenario-list.json"), query, ["featureId", "state"]);
    case "GET execution/{}/scenario/{}":
      return scenario(segments[3] ?? "", read);
    case "GET execution/{}/scenario/{}/log":
      return list(await read("log.json"), query);
    case "GET execution/{}/scenario/{}/trace":
      return state(await read("trace.json"));
    case "GET event":
      return new Response(fixtureEventStream(read, query.get("executionId") ?? undefined), {
        headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-cache" },
      });
    default:
      return error(read, 404, "NOT_FOUND");
  }
}

// Every event fixture in id order, one per intervalMs, then a keep-alive comment for ever.
export function fixtureEventStream(
  read: Read,
  executionId: string | undefined,
  intervalMs = 1000,
): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  const timers: ReturnType<typeof setTimeout>[] = [];
  const wait = (ms: number): Promise<void> =>
    new Promise((resolve) => timers.push(setTimeout(resolve, ms)));
  let cancelled = false;

  return new ReadableStream<Uint8Array>({
    async start(controller): Promise<void> {
      const envelopes = (await Promise.all(EVENT_TYPES.map((t) => read(`event/${t}.json`))))
        .map(asObject)
        .filter((e) => delivered(String(e.eventType), executionId))
        .sort((a, b) => String(a.eventId).localeCompare(String(b.eventId)));
      for (const envelope of envelopes) {
        await wait(intervalMs);
        if (cancelled) return;
        controller.enqueue(
          encoder.encode(
            `id: ${envelope.eventId}\nevent: ${envelope.eventType}\ndata: ${JSON.stringify(envelope)}\n\n`,
          ),
        );
      }
      while (!cancelled) {
        controller.enqueue(encoder.encode(": keep-alive\n\n"));
        await wait(KEEP_ALIVE_MS);
      }
    },
    cancel(): void {
      cancelled = true;
      for (const t of timers) clearTimeout(t);
    },
  });
}

// StreamResetEvent is left out: it would only make every page re-read the same fixtures.
function delivered(eventType: string, executionId: string | undefined): boolean {
  if (eventType === "StreamResetEvent") return false;
  if (eventType === "ExecutionAttributeValueChangeEvent") return executionId === undefined;
  if (eventType.startsWith("Scenario")) return executionId !== undefined;
  return true;
}

// In execution/{id}/scenario/{sid}/… and project/{name}/…, the segments after "execution",
// "project" and "scenario" are ids.
function isIdAt(segments: string[], i: number): boolean {
  const before = segments[i - 1];
  return (
    ((before === "execution" || before === "project") && i === 1) ||
    ((before === "scenario" || before === "preset") && i === 3)
  );
}

function asObject(value: unknown): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error("fixture: expected a JSON object");
  }
  return value as Record<string, unknown>;
}

function json(body: unknown, status = 200, headers: Record<string, string> = {}): Response {
  return Response.json(body, { status, headers });
}

function state(body: unknown): Response {
  return json(body, 200, { "X-Event-Id": FIXTURE_EVENT_ID });
}

async function error(read: Read, status: number, code: string): Promise<Response> {
  return json(await read(`error/${code}.json`), status);
}

function list(
  items: unknown,
  query: URLSearchParams,
  filters: string[] = [],
  headers: Record<string, string> = {},
): Response {
  if (!Array.isArray(items)) throw new Error("fixture: expected a JSON array");
  const matching = items.filter((item: unknown) =>
    filters.every((f) => {
      const wanted = query.get(f);
      return wanted === null || asObject(item)[f] === wanted;
    }),
  );
  const offset = Number(query.get("offset") ?? 0);
  const limit = query.get("limit");
  const page = matching.slice(offset, limit === null ? undefined : offset + Number(limit));
  return json(page, 200, {
    "X-Total-Count": String(matching.length),
    "X-Result-Count": String(page.length),
    "X-Event-Id": FIXTURE_EVENT_ID,
    ...headers,
  });
}

function vocabulary(request: Request, document: unknown): Response {
  if (request.headers.get("Accept")?.includes("application/yaml")) {
    return new Response(Bun.YAML.stringify(document, null, 2), {
      headers: { "Content-Type": "application/yaml" },
    });
  }
  return json(document);
}

async function body(request: Request): Promise<Record<string, unknown> | undefined> {
  try {
    return asObject(await request.json());
  } catch {
    return undefined;
  }
}

async function validation(request: Request, read: Read): Promise<Response> {
  const sent = await body(request);
  if (sent === undefined) return error(read, 400, "INVALID_BODY");
  const project = String(sent.project ?? "");
  if (project.includes("invalid")) return json(await read("validation-invalid.json"));
  if (project.includes("missing")) return error(read, 400, "PATH_NOT_FOUND");
  return json(await read("validation-ok.json"));
}

async function create(request: Request, read: Read): Promise<Response> {
  const sent = await body(request);
  if (sent === undefined) return error(read, 400, "INVALID_BODY");
  if (sent.name === "taken") return error(read, 400, "INVALID_REQUEST");
  const execution = asObject(await read("execution.json"));
  return json(execution, 201, { Location: String(execution.href) });
}

async function scenario(sid: string, read: Read): Promise<Response> {
  const failed = asObject(await read(FAILED_SCENARIO_FIXTURE));
  return state(sid === failed.id ? failed : await read("scenario.json"));
}

async function addProject(request: Request, read: Read): Promise<Response> {
  const sent = await body(request);
  if (sent === undefined) return error(read, 400, "INVALID_BODY");
  if (sent.name === "taken") return error(read, 409, "PROJECT_NAME_TAKEN");
  const project = asObject(await read("project.json"));
  return json(project, 201, { Location: String(project.href) });
}

async function repositoryTree(request: Request, read: Read): Promise<Response> {
  const sent = await body(request);
  if (sent === undefined) return error(read, 400, "INVALID_BODY");
  if (String(sent.uri ?? "").includes("missing")) return error(read, 400, "GIT_FAILED");
  return json(await read("repository-tree.json"));
}

// Only a feature file, the index, the values file and a preset file are read.
async function projectFile(path: string, read: Read): Promise<Response> {
  if (
    !path.endsWith(".feature") &&
    !/^(index|values|[a-z0-9_]+\.preset)\.(yaml|json)$/.test(path)
  ) {
    return error(read, 400, "INVALID_REQUEST");
  }
  if (path.includes("large")) return error(read, 413, "FILE_TOO_LARGE");
  return new Response(await Bun.file(join(GOLDEN_DIR, "project-file.txt")).text(), {
    headers: { "Content-Type": "text/plain; charset=utf-8" },
  });
}
