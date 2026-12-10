// The API's shapes, under the names the app uses, from openapi.ts, which `bun run openapi` generates
// from cli/api/web/v1/openapi.yaml. A key marked ? is one the server omits when it has no value.
import { members } from "./decode";
import type { components } from "./openapi";

type Schemas = components["schemas"];

export type ExecutionState = Schemas["ExecutionState"];
export type ScenarioState = Schemas["State"];
export type StepState = Exclude<ScenarioState, "PENDING">;
export type ScenarioReason = NonNullable<Schemas["ScenarioFields"]["reason"]>;
export type ProblemType = Schemas["ValidateProblem"]["type"];
export type ScenarioCount = Schemas["ScenarioCount"];
export type ErrorCode = Schemas["ErrorCode"];
// The spec leaves a setting's value untyped; the UI shows only scalars and lists of them, and a
// sensitive entry has no value at all.
export type EntryValue = string | number | boolean | ReadonlyArray<string | number | boolean>;
export type Entry =
  | { key: string; sensitive: true }
  | { key: string; sensitive?: never; value?: EntryValue };

export type Info = Schemas["Info"];
export type Plugin = Omit<Schemas["Plugin"], "setting"> & { setting?: Entry[] };
export type Problem = Schemas["ValidateProblem"];
export type ValidationFeature = Schemas["ValidateFeature"];
export type Validation = Schemas["ValidateResult"];
export type ProjectParameter = Schemas["ProjectParameter"];
export type ProjectType = Schemas["ProjectType"];
export type Preset = Schemas["PresetResource"];
export type PresetParameter = Schemas["PresetParameter"];
export type PresetScenario = Schemas["PresetScenario"];
export type PresetCreate = Schemas["CreatePresetRequest"];
export type PresetUpdate = Schemas["UpdatePresetRequest"];
export type ProjectKind = Schemas["ProjectFields"]["kind"];
export type Project = Schemas["ProjectResource"];
// Home's card: the project with its latest execution and how many of its executions run.
export type ProjectItem = Schemas["ProjectItem"];
export type AddProject = Schemas["AddProjectRequest"];
export type FetchResult = Schemas["FetchResult"];
export type RepositoryFolder = Schemas["RepositoryFolder"];
export type RepositoryTree = Schemas["RepositoryTree"];
export type ValidateRequest = Schemas["ValidateRequest"];
export type ParameterSchema = Schemas["ParameterSchema"];
export type ExecutionCreate = Schemas["CreateExecutionRequest"];
// A REST resource carries the link to itself; an event does not (the UI builds links from ids).
export type WithHref<T> = T & { href: string };
export type Execution = Schemas["Execution"];
export type Feature = Schemas["Feature"];
export type CurrentStep = Schemas["CurrentStep"];
export type ScenarioSummary = Omit<Schemas["ScenarioFields"], "engine" | "step">;
export type Scenario = Schemas["ScenarioFields"];
export type Step = Schemas["Step"];
export type StepProgress = Schemas["StepProgress"];
export type EngineActivity = Schemas["Engine"];
export type LogEntry = Omit<Schemas["LogEntry"], "field"> & { field?: Record<string, unknown> };
export type TraceRequest = Schemas["TraceRequest"];
export type TraceStep = Schemas["TraceStep"];
export type Trace = Schemas["Trace"];
export type ErrorDetail = Schemas["FieldError"];
export type ApiErrorBody = Schemas["Error"];

// The vocabulary document keeps its hand-written shape: the spec takes it from the vocabulary schema,
// whose generated form loses the JSON Schema a type carries. Every key is always written but a
// sentence's block and a block's columns.
export interface Vocabulary {
  apiVersion: string;
  kind: string;
  metadata: VocabularyMetadata;
  spec: VocabularySpec;
}
export interface VocabularyMetadata {
  cli: { version: string; hash: string };
  repository: string;
  engine: string;
}
export interface VocabularySpec {
  types: VocabularyType[];
  dynamicValues: VocabularyDynamicValue[];
  sentences: VocabularySentence[];
}
export interface VocabularyType {
  name: string;
  description: string;
  schema: Record<string, unknown>;
  examples: string[];
  builtin: boolean;
}
export interface VocabularyDynamicValue {
  path: string;
  description: string;
}
export interface VocabularySentence {
  keyword: string;
  text: string;
  description: string;
  example: string;
  source: string;
  parameters: VocabularyParameter[];
  block?: VocabularyBlock;
}
export interface VocabularyParameter {
  name: string;
  type: string;
}
export interface VocabularyBlock {
  kind: "table" | "docstring";
  columns?: VocabularyColumn[];
}
export interface VocabularyColumn {
  name: string;
  required: boolean;
  type: string;
}

export type EventEnvelope = Schemas["Event"];
export type ScenarioStateChange = Schemas["ScenarioStateChangeEvent"]["event"];
export type ScenarioAttributeValueChange = Schemas["ScenarioAttributeValueChangeEvent"]["event"];
export type EventType = EventEnvelope["eventType"];

export const EVENT_TYPES: readonly EventType[] = members<EventType>({
  ExecutionCreateEvent: true,
  ExecutionStateChangeEvent: true,
  ExecutionAttributeValueChangeEvent: true,
  ExecutionDeleteEvent: true,
  ScenarioStateChangeEvent: true,
  ScenarioAttributeValueChangeEvent: true,
  StreamResetEvent: true,
});

export const ERROR_CODES: readonly ErrorCode[] = members<ErrorCode>({
  INVALID_REQUEST: true,
  INVALID_BODY: true,
  ATTRIBUTE_NOT_PATCHABLE: true,
  INVALID_STATE_TRANSITION: true,
  PATH_NOT_FOUND: true,
  INVALID_PROJECT: true,
  CONCURRENCY_ABOVE_LIMIT: true,
  INVALID_PARAMETER_NAME: true,
  NOT_FOUND: true,
  FILE_TOO_LARGE: true,
  EXECUTION_NAME_TAKEN: true,
  PROJECT_NAME_TAKEN: true,
  PRESET_NAME_TAKEN: true,
  PROJECT_RUNNING: true,
  COMMIT_CHANGED: true,
  GIT_FAILED: true,
  NOT_FINISHED: true,
  ALREADY_FINISHED: true,
  SHUTTING_DOWN: true,
  FORBIDDEN_ORIGIN: true,
  UNSUPPORTED_MEDIA_TYPE: true,
  INTERNAL: true,
});
