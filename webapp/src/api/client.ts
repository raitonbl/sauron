import { arr, type Decoder } from "./decode";
import {
  decodeApiErrorBody,
  decodeCollection,
  decodeCollectionParameter,
  decodeEntry,
  decodeExecution,
  decodeFeature,
  decodeInfo,
  decodeLogEntry,
  decodePlugin,
  decodeScenario,
  decodeScenarioSummary,
  decodeTrace,
  decodeValidation,
  decodeVocabulary,
} from "./decoders";
import type {
  ApiErrorBody,
  Collection,
  CollectionParameter,
  Entry,
  Execution,
  ExecutionCreate,
  Feature,
  Info,
  LogEntry,
  Plugin,
  Scenario,
  ScenarioState,
  ScenarioSummary,
  Trace,
  Validation,
  Vocabulary,
} from "./types";

const BASE = "/api/v1";

export interface Listed<T> {
  items: T[];
  totalCount: number;
  resultCount: number;
  eventId?: string;
}

export interface Snapshot<T> {
  value: T;
  eventId?: string;
}

export class ApiError extends Error {
  override name = "ApiError";
  readonly status: number;
  readonly body: ApiErrorBody;

  constructor(status: number, body: ApiErrorBody) {
    super(`${status} ${body.code}: ${body.reason}`);
    this.status = status;
    this.body = body;
  }
}

export function isApiError(e: unknown, code?: string): e is ApiError {
  return e instanceof ApiError && (code === undefined || e.body.code === code);
}

export type FetchFn = (input: string, init?: RequestInit) => Promise<Response>;

export type ApiClient = {
  getInfo(): Promise<Info>;
  listConfiguration(): Promise<Listed<Entry>>;
  listPlugins(): Promise<Listed<Plugin>>;
  getVocabulary(): Promise<Vocabulary>;
  getVocabularyText(format: "json" | "yaml"): Promise<string>;
  listCollections(): Promise<Listed<Collection>>;
  listCollectionParameters(collection: string): Promise<Listed<CollectionParameter>>;
  readCollectionFile(collection: string, path: string): Promise<string>;
  validate(collection: string): Promise<Validation>;
  listExecutions(): Promise<Listed<Execution>>;
  createExecution(body: ExecutionCreate): Promise<Execution>;
  getExecution(id: string): Promise<Snapshot<Execution>>;
  cancelExecution(id: string): Promise<Execution>;
  deleteExecution(id: string): Promise<void>;
  listFeatures(id: string): Promise<Listed<Feature>>;
  listScenarios(
    id: string,
    query?: { featureId?: string; state?: ScenarioState },
  ): Promise<Listed<ScenarioSummary>>;
  getScenario(id: string, scenarioId: string): Promise<Snapshot<Scenario>>;
  listLog(id: string, scenarioId: string, offset: number, limit: number): Promise<Listed<LogEntry>>;
  getTrace(id: string, scenarioId: string): Promise<Trace>;
};

function execution(id: string, ...rest: string[]): string {
  return [`${BASE}/execution`, id, ...rest]
    .map((s, i) => (i === 0 ? s : encodeURIComponent(s)))
    .join("/");
}

function withQuery(path: string, query: Record<string, string | number | undefined>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined) {
      params.set(key, String(value));
    }
  }
  const search = params.toString();
  return search === "" ? path : `${path}?${search}`;
}

function jsonBody(body: unknown): RequestInit {
  return { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
}

function count(response: Response, name: string, fallback: number): number {
  const value = Number.parseInt(response.headers.get(name) ?? "", 10);
  return Number.isNaN(value) ? fallback : value;
}

function eventIdOf(response: Response): { eventId?: string } {
  const eventId = response.headers.get("X-Event-Id");
  return eventId === null ? {} : { eventId };
}

async function errorOf(response: Response): Promise<ApiError> {
  const text = await response.text();
  try {
    return new ApiError(response.status, decodeApiErrorBody(JSON.parse(text)));
  } catch {
    // Not an Error body: a proxy's page or an empty gateway answer.
    const reason = `${response.status} ${response.statusText}`.trim();
    return new ApiError(response.status, { code: "INTERNAL", reason });
  }
}

export function createApiClient(fetchFn: FetchFn = fetch): ApiClient {
  async function send(path: string, init: RequestInit = {}): Promise<Response> {
    const response = await fetchFn(path, init);
    if (!response.ok) {
      throw await errorOf(response);
    }
    return response;
  }

  async function read<T>(
    path: string,
    decode: Decoder<T>,
    init?: RequestInit,
  ): Promise<{ value: T; response: Response }> {
    const response = await send(path, init);
    const json: unknown = await response.json();
    return { value: decode(json), response };
  }

  async function get<T>(path: string, decode: Decoder<T>, init?: RequestInit): Promise<T> {
    return (await read(path, decode, init)).value;
  }

  async function snapshot<T>(path: string, decode: Decoder<T>): Promise<Snapshot<T>> {
    const { value, response } = await read(path, decode);
    return { value, ...eventIdOf(response) };
  }

  async function list<T>(path: string, decode: Decoder<T>): Promise<Listed<T>> {
    const { value: items, response } = await read(path, arr(decode));
    return {
      items,
      totalCount: count(response, "X-Total-Count", items.length),
      resultCount: count(response, "X-Result-Count", items.length),
      ...eventIdOf(response),
    };
  }

  return {
    getInfo: () => get(`${BASE}/info`, decodeInfo),
    listConfiguration: () => list(`${BASE}/configuration`, decodeEntry),
    listPlugins: () => list(`${BASE}/plugin`, decodePlugin),
    getVocabulary: () =>
      get(`${BASE}/vocabulary`, decodeVocabulary, { headers: { Accept: "application/json" } }),
    getVocabularyText: async (format) => {
      const response = await send(`${BASE}/vocabulary`, {
        headers: { Accept: `application/${format}` },
      });
      return response.text();
    },
    listCollections: () => list(`${BASE}/collection`, decodeCollection),
    listCollectionParameters: (collection) =>
      list(
        `${BASE}/collection/${encodeURIComponent(collection)}/parameter`,
        decodeCollectionParameter,
      ),
    readCollectionFile: async (collection, path) => {
      const response = await send(
        withQuery(`${BASE}/collection/${encodeURIComponent(collection)}/file`, { path }),
      );
      return response.text();
    },
    validate: (collection) =>
      get(`${BASE}/validation`, decodeValidation, { method: "POST", ...jsonBody({ collection }) }),
    listExecutions: () => list(`${BASE}/execution`, decodeExecution),
    createExecution: (body) =>
      get(`${BASE}/execution`, decodeExecution, { method: "POST", ...jsonBody(body) }),
    getExecution: (id) => snapshot(execution(id), decodeExecution),
    cancelExecution: (id) =>
      get(execution(id), decodeExecution, {
        method: "PATCH",
        ...jsonBody({ state: "CANCELLING" }),
      }),
    deleteExecution: async (id) => {
      await send(execution(id), { method: "DELETE" });
    },
    listFeatures: (id) => list(execution(id, "feature"), decodeFeature),
    listScenarios: (id, query = {}) =>
      list(
        withQuery(execution(id, "scenario"), { featureId: query.featureId, state: query.state }),
        decodeScenarioSummary,
      ),
    getScenario: (id, scenarioId) =>
      snapshot(execution(id, "scenario", scenarioId), decodeScenario),
    listLog: (id, scenarioId, offset, limit) =>
      list(
        withQuery(execution(id, "scenario", scenarioId, "log"), { offset, limit }),
        decodeLogEntry,
      ),
    getTrace: (id, scenarioId) => get(execution(id, "scenario", scenarioId, "trace"), decodeTrace),
  };
}
