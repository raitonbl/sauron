import { arr, type Decoder } from "./decode";
import {
  decodeApiErrorBody,
  decodeEntry,
  decodeExecution,
  decodeFeature,
  decodeFetchResult,
  decodeInfo,
  decodeLogEntry,
  decodePlugin,
  decodePreset,
  decodePresetScenario,
  decodeProject,
  decodeProjectItem,
  decodeProjectParameter,
  decodeProjectType,
  decodeRepositoryTree,
  decodeScenario,
  decodeScenarioSummary,
  decodeTrace,
  decodeValidation,
  decodeVocabulary,
} from "./decoders";
import type {
  AddProject,
  ApiErrorBody,
  Entry,
  Execution,
  ExecutionCreate,
  ExecutionState,
  Feature,
  FetchResult,
  Info,
  LogEntry,
  Plugin,
  Preset,
  PresetCreate,
  PresetScenario,
  PresetUpdate,
  Project,
  ProjectItem,
  ProjectParameter,
  ProjectType,
  RepositoryTree,
  Scenario,
  ScenarioState,
  ScenarioSummary,
  Trace,
  ValidateRequest,
  Validation,
  Vocabulary,
} from "./types";

const BASE = "/api/v1";

export interface Listed<T> {
  items: T[];
  totalCount: number;
  resultCount: number;
  // The selected scenarios, as a preset list counts them; only that list answers it.
  scenarioCount?: number;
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
  listProjects(): Promise<Listed<ProjectItem>>;
  getProject(name: string): Promise<Project>;
  addProject(body: AddProject): Promise<Project>;
  updateProject(name: string, ref: string): Promise<Project>;
  removeProject(name: string): Promise<void>;
  // A Git project's clone is fetched at its ref; the commit it answers is the one every later
  // request of a run names. A local project answers none.
  fetchProject(name: string): Promise<FetchResult>;
  listProjectParameters(name: string, query?: SelectionQuery): Promise<Listed<ProjectParameter>>;
  listProjectTypes(name: string, commit?: string): Promise<Listed<ProjectType>>;
  // Each value is set as given, or removed when null; all or none.
  saveProjectValues(name: string, values: Readonly<Record<string, string | null>>): Promise<void>;
  listPresets(name: string, query?: SelectionQuery): Promise<Listed<Preset>>;
  // The scenarios that read the preset; totalCount is all of them, whatever the limit.
  listPresetScenarios(
    name: string,
    preset: string,
    limit?: number,
  ): Promise<Listed<PresetScenario>>;
  createPreset(name: string, body: PresetCreate): Promise<Preset>;
  updatePreset(name: string, preset: string, body: PresetUpdate): Promise<Preset>;
  removePreset(name: string, preset: string): Promise<void>;
  readProjectFile(name: string, path: string, commit?: string): Promise<string>;
  browseRepository(uri: string, ref: string): Promise<RepositoryTree>;
  validate(body: ValidateRequest): Promise<Validation>;
  listExecutions(query?: {
    project?: string;
    state?: ExecutionState[];
  }): Promise<Listed<Execution>>;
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

// What a run reads: the commit a Git project is pinned at, and the scenarios it was given.
export interface SelectionQuery {
  commit?: string | undefined;
  scenario?: readonly string[];
}

function resourcePath(kind: "project" | "execution", id: string, ...rest: string[]): string {
  return [`${BASE}/${kind}`, id, ...rest]
    .map((s, i) => (i === 0 ? s : encodeURIComponent(s)))
    .join("/");
}

function withQuery(
  path: string,
  query: Record<string, string | number | readonly string[] | undefined>,
): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (Array.isArray(value)) {
      for (const each of value) {
        params.append(key, each);
      }
    } else if (value !== undefined) {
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

function scenarioCountOf(response: Response): { scenarioCount?: number } {
  const scenarioCount = count(response, "X-Scenario-Count", Number.NaN);
  return Number.isNaN(scenarioCount) ? {} : { scenarioCount };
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
      ...scenarioCountOf(response),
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
    listProjects: () => list(`${BASE}/project`, decodeProjectItem),
    getProject: (name) => get(resourcePath("project", name), decodeProject),
    addProject: (body) =>
      get(`${BASE}/project`, decodeProject, { method: "POST", ...jsonBody(body) }),
    updateProject: (name, ref) =>
      get(resourcePath("project", name), decodeProject, { method: "PATCH", ...jsonBody({ ref }) }),
    removeProject: async (name) => {
      await send(resourcePath("project", name), { method: "DELETE" });
    },
    fetchProject: (name) =>
      get(resourcePath("project", name, "fetch"), decodeFetchResult, { method: "POST" }),
    listProjectParameters: (name, query = {}) =>
      list(
        withQuery(resourcePath("project", name, "parameter"), {
          commit: query.commit,
          scenario: query.scenario,
        }),
        decodeProjectParameter,
      ),
    listProjectTypes: (name, commit) =>
      list(withQuery(resourcePath("project", name, "type"), { commit }), decodeProjectType),
    saveProjectValues: async (name, values) => {
      await send(resourcePath("project", name, "value"), { method: "PATCH", ...jsonBody(values) });
    },
    listPresets: (name, query = {}) =>
      list(
        withQuery(resourcePath("project", name, "preset"), {
          commit: query.commit,
          scenario: query.scenario,
        }),
        decodePreset,
      ),
    listPresetScenarios: (name, preset, limit) =>
      list(
        withQuery(resourcePath("project", name, "preset", preset, "scenario"), { limit }),
        decodePresetScenario,
      ),
    createPreset: (name, body) =>
      get(resourcePath("project", name, "preset"), decodePreset, {
        method: "POST",
        ...jsonBody(body),
      }),
    updatePreset: (name, preset, body) =>
      get(resourcePath("project", name, "preset", preset), decodePreset, {
        method: "PATCH",
        ...jsonBody(body),
      }),
    removePreset: async (name, preset) => {
      await send(resourcePath("project", name, "preset", preset), { method: "DELETE" });
    },
    readProjectFile: async (name, path, commit) => {
      const response = await send(
        withQuery(resourcePath("project", name, "file"), { path, commit }),
      );
      return response.text();
    },
    browseRepository: (uri, ref) =>
      get(`${BASE}/repository/tree`, decodeRepositoryTree, {
        method: "POST",
        ...jsonBody({ uri, ref }),
      }),
    validate: (body) =>
      get(`${BASE}/validation`, decodeValidation, { method: "POST", ...jsonBody(body) }),
    listExecutions: (query = {}) =>
      list(
        withQuery(`${BASE}/execution`, { project: query.project, state: query.state }),
        decodeExecution,
      ),
    createExecution: (body) =>
      get(`${BASE}/execution`, decodeExecution, { method: "POST", ...jsonBody(body) }),
    getExecution: (id) => snapshot(resourcePath("execution", id), decodeExecution),
    cancelExecution: (id) =>
      get(resourcePath("execution", id), decodeExecution, {
        method: "PATCH",
        ...jsonBody({ state: "CANCELLING" }),
      }),
    deleteExecution: async (id) => {
      await send(resourcePath("execution", id), { method: "DELETE" });
    },
    listFeatures: (id) => list(resourcePath("execution", id, "feature"), decodeFeature),
    listScenarios: (id, query = {}) =>
      list(
        withQuery(resourcePath("execution", id, "scenario"), {
          featureId: query.featureId,
          state: query.state,
        }),
        decodeScenarioSummary,
      ),
    getScenario: (id, scenarioId) =>
      snapshot(resourcePath("execution", id, "scenario", scenarioId), decodeScenario),
    listLog: (id, scenarioId, offset, limit) =>
      list(
        withQuery(resourcePath("execution", id, "scenario", scenarioId, "log"), { offset, limit }),
        decodeLogEntry,
      ),
    getTrace: (id, scenarioId) =>
      get(resourcePath("execution", id, "scenario", scenarioId, "trace"), decodeTrace),
  };
}
