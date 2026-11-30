// The API's shapes, written by hand from the design's §4. A key marked ? is one the server omits
// when it has no value.

export type ExecutionState =
  | "STARTING"
  | "RUNNING"
  | "CANCELLING"
  | "COMPLETE"
  | "FAILED"
  | "ERRORED"
  | "STOPPED";
export type ScenarioState =
  | "PENDING"
  | "RUNNING"
  | "PASSED"
  | "FAILED"
  | "ERRORED"
  | "SKIPPED"
  | "CANCELLED";
export type StepState = Exclude<ScenarioState, "PENDING">;
export type ScenarioReason = "UNDEFINED" | "TIMED-OUT" | "NO-STEPS" | "DRAINED";
export type ProblemType =
  | "SYNTAX"
  | "GROUP"
  | "UNDEFINED-STEP"
  | "UNSUPPORTED-STEP"
  | "INVALID-VALUE";
export type ScenarioCount = Readonly<Record<ScenarioState, number>>;
export type EntryValue = string | number | boolean | ReadonlyArray<string | number | boolean>;
export type Entry =
  | { key: string; sensitive: true }
  | { key: string; sensitive?: never; value?: EntryValue };

export interface Info {
  version: string;
  hash?: string;
  repository: { kind: string };
  engine: { name: string; kind: string };
  maximumConcurrency: number;
}
export interface Plugin {
  id: string;
  name: string;
  description?: string;
  version: string;
  kind?: string;
  setting?: Entry[];
}
export interface Problem {
  type: ProblemType;
  line?: number;
  reason: string;
}
export interface ValidationFeature {
  path: string;
  name?: string;
  numberOfScenarios: number;
  problem?: Problem[];
}
export interface Validation {
  state: "OK" | "INVALID";
  feature?: ValidationFeature[];
}
export interface Collection {
  name: string;
}
export interface ExecutionCreate {
  name: string;
  collection: string;
  reportDirectory: string;
  parameters?: Record<string, string>;
  maximumConcurrency?: number;
}
// A REST resource carries the link to itself; an event does not (the UI builds links from ids).
export type WithHref<T> = T & { href: string };
export interface Execution {
  id: string;
  name: string;
  path: string;
  collection: string;
  parameters?: Record<string, string>;
  maximumConcurrency: number;
  reportDirectory: string;
  state: ExecutionState;
  error?: string;
  creationDate: string;
  startDate?: string;
  completionDate?: string;
  scenarioCount: ScenarioCount;
}
export interface Feature {
  id: string;
  name?: string;
  description?: string;
  path: string;
  state: ScenarioState;
  startDate?: string;
  completionDate?: string;
  scenarioCount: ScenarioCount;
}
export interface CurrentStep {
  index: number;
  keyword: string;
  text: string;
}
export interface ScenarioSummary {
  id: string;
  featureId: string;
  name: string;
  tag?: string[];
  line: number;
  executionGroup?: string;
  state: ScenarioState;
  reason?: ScenarioReason;
  error?: string;
  pendingDate?: string;
  startDate?: string;
  completionDate?: string;
  stepCount: number;
  finishedStepCount: number;
  currentStep?: CurrentStep;
}
export interface Step {
  index: number;
  keyword: string;
  text: string;
  state?: StepState;
  startDate?: string;
  duration?: number;
  error?: string;
  expected?: string;
  actual?: string;
  /** Only while the step runs and waits on an outside service. */
  progress?: StepProgress;
}
export interface StepProgress {
  message: string;
  attempt: number;
}
export interface EngineActivity {
  branch?: string;
  commit?: string;
  mergeRequest?: { id: number; url?: string };
  gitEvent?: string;
  gitEventDate?: string;
  workflow?: { id: string; url?: string }[];
}
export interface Scenario extends ScenarioSummary {
  engine?: EngineActivity;
  step?: Step[];
}
export interface LogEntry {
  time?: string;
  level?: string;
  message?: string;
  field?: Record<string, unknown>;
}
export interface TraceRequest {
  method: string;
  url?: string;
  status?: number;
  startDate?: string;
  duration: number;
}
export interface TraceStep {
  index: number;
  keyword?: string;
  text?: string;
  startDate?: string;
  duration?: number;
  state?: StepState;
  request?: TraceRequest[];
}
export interface Trace {
  traceId?: string;
  startDate?: string;
  duration?: number;
  step?: TraceStep[];
  request?: TraceRequest[];
}
export interface ErrorDetail {
  field?: string;
  code: string;
  reason: string;
}
export interface ApiErrorBody {
  code: string;
  reason: string;
  message?: string;
  detail?: ErrorDetail[];
  validation?: Validation;
}

// The vocabulary document: the json tags of cli/internal/usecase/vocabulary_document.go, every key
// always written but a sentence's block and a block's columns.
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

interface Envelope<T extends string, E> {
  eventId: string;
  eventTime: string;
  eventType: T;
  event: E;
}
export interface ScenarioStateChange {
  executionId: string;
  scenario: ScenarioSummary;
  feature: Feature;
  executionCount: ScenarioCount;
}
export interface ScenarioAttributeValueChange {
  executionId: string;
  scenario: { id: string; currentStep?: CurrentStep; finishedStepCount: number };
  step?: Step;
  engine?: EngineActivity;
}
export type EventEnvelope =
  | Envelope<"ExecutionCreateEvent", { execution: Execution }>
  | Envelope<"ExecutionStateChangeEvent", { execution: Execution }>
  | Envelope<
      "ExecutionAttributeValueChangeEvent",
      { execution: { id: string; scenarioCount: ScenarioCount } }
    >
  | Envelope<"ExecutionDeleteEvent", { execution: { id: string } }>
  | Envelope<"ScenarioStateChangeEvent", ScenarioStateChange>
  | Envelope<"ScenarioAttributeValueChangeEvent", ScenarioAttributeValueChange>
  | Envelope<"StreamResetEvent", Record<string, never>>;
export type EventType = EventEnvelope["eventType"];

export const EVENT_TYPES: readonly EventType[] = [
  "ExecutionCreateEvent",
  "ExecutionStateChangeEvent",
  "ExecutionAttributeValueChangeEvent",
  "ExecutionDeleteEvent",
  "ScenarioStateChangeEvent",
  "ScenarioAttributeValueChangeEvent",
  "StreamResetEvent",
];
