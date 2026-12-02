import { join } from "node:path";
import {
  type ApiClient,
  ApiError,
  type Listed,
  type ProjectParameters,
  type Snapshot,
} from "../src/api/client";
import { arr } from "../src/api/decode";
import {
  decodeApiErrorBody,
  decodeExecution,
  decodeFeature,
  decodeProject,
  decodeScenarioSummary,
} from "../src/api/decoders";
import type {
  Execution,
  Feature,
  ProjectParameter,
  ProjectType,
  ScenarioSummary,
} from "../src/api/types";

const GOLDEN = join(import.meta.dir, "../../cli/internal/console/web/rest/testdata/golden");

export const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

// Older than every event id of the fixtures, so no fixture event is dropped as already held.
export const LOADED_AT = "01M8GP0000";

// Stands in for the browser's EventSource, which happy-dom does not provide.
export class FakeSource {
  static last: FakeSource | undefined;
  readyState = 1;
  private readonly listeners = new Map<string, ((e: MessageEvent<string>) => void)[]>();

  constructor(readonly url: string) {
    FakeSource.last = this;
  }

  addEventListener(type: string, listener: (e: MessageEvent<string>) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }

  close(): void {
    this.readyState = 2;
  }

  // The browser gave up on the stream.
  fail(): void {
    this.readyState = 2;
    for (const listener of this.listeners.get("error") ?? []) {
      listener(new MessageEvent<string>("error"));
    }
  }

  emit(type: string, envelope: unknown): void {
    const event = new MessageEvent<string>(type, { data: JSON.stringify(envelope) });
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event);
    }
  }
}

export function source(): FakeSource {
  if (FakeSource.last === undefined) {
    throw new Error("no stream opened");
  }
  return FakeSource.last;
}

export async function apiError(status: number, code: string): Promise<ApiError> {
  return new ApiError(status, decodeApiErrorBody(await golden(`error/${code}.json`)));
}

export function listed<T>(items: T[]): Listed<T> {
  return { items, totalCount: items.length, resultCount: items.length, eventId: LOADED_AT };
}

// The parameters response: a page of parameters and the index's custom types.
export function parametersOf(
  items: ProjectParameter[],
  types: ProjectType[] = [],
): ProjectParameters {
  return { ...listed(items), types };
}

export async function scenarioList(): Promise<ScenarioSummary[]> {
  return arr(decodeScenarioSummary)(await golden("scenario-list.json"));
}

export async function featureList(): Promise<Feature[]> {
  return arr(decodeFeature)(await golden("feature-list.json"));
}

// An execution page's client, answering from the fixtures unless overridden.
export function executionClient(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    getExecution: async (): Promise<Snapshot<Execution>> => ({
      value: decodeExecution(await golden("execution.json")),
      eventId: LOADED_AT,
    }),
    listFeatures: async () => listed(await featureList()),
    listScenarios: async () => listed(await scenarioList()),
    cancelExecution: () => new Promise(() => {}),
    getProject: async () => decodeProject(await golden("project.json")),
    ...overrides,
  } as unknown as ApiClient;
}

// executionClient with every fixture read up front, so its answers need no I/O: a test under fake
// timers can settle them by flushing microtasks.
export async function preloadedClient(overrides: Partial<ApiClient> = {}): Promise<ApiClient> {
  const execution = decodeExecution(await golden("execution.json"));
  const features = await featureList();
  const scenarios = await scenarioList();
  return executionClient({
    getExecution: async () => ({ value: execution, eventId: LOADED_AT }),
    listFeatures: async () => listed(features),
    listScenarios: async () => listed(scenarios),
    ...overrides,
  });
}

export async function settle(): Promise<void> {
  for (let i = 0; i < 10; i++) {
    await Promise.resolve();
  }
}
