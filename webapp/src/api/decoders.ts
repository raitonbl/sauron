import {
  arr,
  bool,
  type Decoder,
  members,
  num,
  obj,
  oneOf,
  opt,
  raw,
  rec,
  type Shape,
  str,
} from "./decode";
import {
  type ApiErrorBody,
  type CurrentStep,
  type EngineActivity,
  type Entry,
  type EntryValue,
  ERROR_CODES,
  EVENT_TYPES,
  type EventEnvelope,
  type Execution,
  type ExecutionState,
  type Feature,
  type FetchResult,
  type Info,
  type LogEntry,
  type ParameterSchema,
  type Plugin,
  type Preset,
  type PresetParameter,
  type PresetScenario,
  type Project,
  type ProjectItem,
  type ProjectKind,
  type ProjectParameter,
  type ProjectType,
  type RepositoryFolder,
  type RepositoryTree,
  type Scenario,
  type ScenarioCount,
  type ScenarioState,
  type ScenarioSummary,
  type Step,
  type StepProgress,
  type StepState,
  type Trace,
  type TraceRequest,
  type TraceStep,
  type Validation,
  type Vocabulary,
  type WithHref,
} from "./types";

const executionState = oneOf(
  ...members<ExecutionState>({
    STARTING: true,
    RUNNING: true,
    CANCELLING: true,
    COMPLETE: true,
    FAILED: true,
    ERRORED: true,
    STOPPED: true,
  }),
);
const scenarioState = oneOf(
  ...members<ScenarioState>({
    PENDING: true,
    RUNNING: true,
    PASSED: true,
    FAILED: true,
    ERRORED: true,
    SKIPPED: true,
    CANCELLED: true,
  }),
);
const errorCode = oneOf(...ERROR_CODES);
const stepState = oneOf(
  ...members<StepState>({
    RUNNING: true,
    PASSED: true,
    FAILED: true,
    ERRORED: true,
    SKIPPED: true,
    CANCELLED: true,
  }),
);

const scenarioCount: Decoder<ScenarioCount> = obj<ScenarioCount>({
  PENDING: num,
  RUNNING: num,
  PASSED: num,
  FAILED: num,
  ERRORED: num,
  SKIPPED: num,
  CANCELLED: num,
});

const scalar: Decoder<string | number | boolean> = (value, path = "value") =>
  typeof value === "boolean"
    ? value
    : typeof value === "number"
      ? num(value, path)
      : str(value, path);

const entryValue: Decoder<EntryValue> = (value, path = "value") =>
  Array.isArray(value) ? arr(scalar)(value, path) : scalar(value, path);

// A sensitive entry keeps only its key: a value sent beside "sensitive": true is never read.
export const decodeEntry: Decoder<Entry> = (value, path = "value") => {
  const head = obj({ key: str, sensitive: opt(bool) })(value, path);
  if (head.sensitive === true) {
    return { key: head.key, sensitive: true };
  }
  return obj({ key: str, value: opt(entryValue) })(value, path);
};

export const decodeInfo: Decoder<Info> = obj<Info>({
  version: str,
  hash: opt(str),
  home: str,
  repository: obj({ kind: opt(str) }),
  engine: obj({ name: opt(str), kind: opt(str) }),
  maximumConcurrency: num,
  startDate: str,
});

export const decodePlugin: Decoder<Plugin> = obj<Plugin>({
  id: str,
  name: opt(str),
  description: opt(str),
  version: opt(str),
  kind: opt(str),
  setting: opt(arr(decodeEntry)),
});

export const decodeValidation: Decoder<Validation> = obj<Validation>({
  state: oneOf("OK", "INVALID"),
  feature: opt(
    arr(
      obj({
        path: str,
        name: opt(str),
        numberOfScenarios: num,
        problem: opt(
          arr(
            obj({
              type: oneOf(
                "SYNTAX",
                "GROUP",
                "UNDEFINED-STEP",
                "UNSUPPORTED-STEP",
                "INVALID-VALUE",
                "INVALID-INDEX",
                "INVALID-VALUES",
                "PRESET",
                "INVALID-PRESET",
              ),
              line: opt(num),
              reason: str,
            }),
          ),
        ),
        selected: bool,
        scenario: opt(
          arr(
            obj({
              name: str,
              line: num,
              firstLine: opt(num),
              lastLine: opt(num),
              tags: opt(arr(str)),
            }),
          ),
        ),
      }),
    ),
  ),
});

const parameterSchema: Decoder<ParameterSchema> = obj<ParameterSchema>({
  type: oneOf("string", "integer", "number", "boolean"),
  enum: opt(arr(scalar)),
  pattern: opt(str),
  minLength: opt(num),
  maxLength: opt(num),
  minimum: opt(num),
  maximum: opt(num),
  exclusiveMinimum: opt(num),
  exclusiveMaximum: opt(num),
  format: opt(str),
});

export const decodeProjectParameter: Decoder<ProjectParameter> = obj<ProjectParameter>({
  name: str,
  numberOfScenarios: num,
  schema: parameterSchema,
  required: opt(bool),
  default: opt(str),
  value: opt(str),
  valueSource: opt(oneOf("values", "web", "default")),
  description: opt(str),
  examples: opt(arr(str)),
});

const presetParameter: Decoder<PresetParameter> = obj<PresetParameter>({
  name: str,
  value: str,
  resolvedValue: str,
});

export const decodePreset: Decoder<Preset> = obj<Preset>({
  name: str,
  file: str,
  tag: str,
  numberOfScenarios: num,
  parameters: arr(presetParameter),
  href: str,
});

export const decodePresetScenario: Decoder<PresetScenario> = obj<PresetScenario>({
  path: str,
  name: str,
  line: num,
});

export const decodeProjectType: Decoder<ProjectType> = obj<ProjectType>({
  name: str,
  schema: parameterSchema,
  description: opt(str),
  examples: opt(arr(str)),
});

const executionShape: Shape<Execution> = {
  id: str,
  name: str,
  path: str,
  project: str,
  commit: opt(str),
  ref: opt(str),
  scenario: arr(str),
  numberOfFeatures: opt(num),
  numberOfSelectedScenarios: opt(num),
  parameters: opt(rec(str)),
  presetParameters: opt(rec(rec(str))),
  maximumConcurrency: num,
  tags: arr(str),
  description: opt(str),
  reportDirectory: str,
  state: executionState,
  error: opt(str),
  errorCode: opt(oneOf("INTERRUPTED", "NOT_STARTED", "PROJECT", "INTERNAL")),
  creationDate: str,
  startDate: opt(str),
  completionDate: opt(str),
  scenarioCount,
};

const decodeEventExecution: Decoder<Execution> = obj<Execution>(executionShape);

export const decodeExecution: Decoder<WithHref<Execution>> = obj<WithHref<Execution>>({
  ...executionShape,
  href: str,
});

const projectShape: Shape<Project> = {
  name: str,
  kind: oneOf<ProjectKind>("local", "git"),
  path: str,
  description: opt(str),
  tags: arr(str),
  numberOfFeatures: num,
  uri: opt(str),
  ref: opt(str),
  subPath: opt(str),
  addedAt: opt(str),
  presetsChanged: opt(bool),
  href: str,
};

export const decodeProject: Decoder<Project> = obj<Project>(projectShape);

export const decodeProjectItem: Decoder<ProjectItem> = obj<ProjectItem>({
  ...projectShape,
  numberOfRunningExecutions: num,
  numberOfExecutions: opt(num),
  latestExecution: opt(decodeEventExecution),
});

export const decodeFetchResult: Decoder<FetchResult> = obj<FetchResult>({ commit: opt(str) });

const repositoryFolder: Decoder<RepositoryFolder> = obj<RepositoryFolder>({
  path: str,
  numberOfFeatures: num,
  index: bool,
  indexFile: opt(str),
  valuesFile: opt(str),
  numberOfScenarios: opt(num),
  numberOfParameters: opt(num),
  numberOfTypes: opt(num),
  name: opt(str),
  description: opt(str),
  tags: opt(arr(str)),
});

export const decodeRepositoryTree: Decoder<RepositoryTree> = obj<RepositoryTree>({
  commit: str,
  folder: arr(repositoryFolder),
});

export const decodeFeature: Decoder<Feature> = obj<Feature>({
  id: str,
  name: opt(str),
  description: opt(str),
  path: str,
  preset: opt(str),
  state: scenarioState,
  startDate: opt(str),
  completionDate: opt(str),
  scenarioCount,
});

const currentStep: Decoder<CurrentStep> = obj<CurrentStep>({ index: num, keyword: str, text: str });

const scenarioSummaryShape: Shape<ScenarioSummary> = {
  id: str,
  featureId: str,
  name: str,
  tag: opt(arr(str)),
  line: num,
  executionGroup: opt(str),
  preset: opt(str),
  state: scenarioState,
  reason: opt(oneOf("UNDEFINED", "TIMED-OUT", "NO-STEPS", "DRAINED")),
  error: opt(str),
  pendingDate: opt(str),
  startDate: opt(str),
  completionDate: opt(str),
  stepCount: num,
  finishedStepCount: num,
  currentStep: opt(currentStep),
};

const decodeEventScenario: Decoder<ScenarioSummary> = obj<ScenarioSummary>(scenarioSummaryShape);

export const decodeScenarioSummary: Decoder<WithHref<ScenarioSummary>> = obj<
  WithHref<ScenarioSummary>
>({ ...scenarioSummaryShape, href: str });

const step: Decoder<Step> = obj<Step>({
  index: num,
  keyword: str,
  text: str,
  state: opt(stepState),
  startDate: opt(str),
  duration: opt(num),
  error: opt(str),
  expected: opt(str),
  actual: opt(str),
  progress: opt(obj<StepProgress>({ message: str, attempt: num })),
});

const engineActivity: Decoder<EngineActivity> = obj<EngineActivity>({
  branch: opt(str),
  commit: opt(str),
  commitMessage: opt(str),
  commitUrl: opt(str),
  mergeRequest: opt(obj({ id: num, url: opt(str) })),
  gitEvent: opt(str),
  gitEventDate: opt(str),
  workflow: opt(arr(obj({ id: str, url: opt(str) }))),
});

export const decodeScenario: Decoder<WithHref<Scenario>> = obj<WithHref<Scenario>>({
  ...scenarioSummaryShape,
  href: str,
  engine: opt(engineActivity),
  step: opt(arr(step)),
});

export const decodeLogEntry: Decoder<LogEntry> = obj<LogEntry>({
  time: opt(str),
  level: opt(str),
  message: opt(str),
  field: opt(rec(raw)),
});

const traceRequest: Decoder<TraceRequest> = obj<TraceRequest>({
  method: opt(str),
  url: opt(str),
  status: opt(num),
  startDate: opt(str),
  duration: num,
});

const traceStep: Decoder<TraceStep> = obj<TraceStep>({
  index: num,
  keyword: opt(str),
  text: opt(str),
  startDate: opt(str),
  duration: opt(num),
  state: opt(stepState),
  request: opt(arr(traceRequest)),
});

export const decodeTrace: Decoder<Trace> = obj<Trace>({
  traceId: opt(str),
  startDate: opt(str),
  duration: opt(num),
  step: opt(arr(traceStep)),
  request: opt(arr(traceRequest)),
});

export const decodeVocabulary: Decoder<Vocabulary> = obj<Vocabulary>({
  apiVersion: str,
  kind: str,
  metadata: obj({ cli: obj({ version: str, hash: str }), repository: str, engine: str }),
  spec: obj({
    types: arr(
      obj({ name: str, description: str, schema: rec(raw), examples: arr(str), builtin: bool }),
    ),
    dynamicValues: arr(obj({ path: str, description: str })),
    sentences: arr(
      obj({
        keyword: str,
        text: str,
        description: str,
        example: str,
        source: str,
        parameters: arr(obj({ name: str, type: str })),
        block: opt(
          obj({
            kind: oneOf("table", "docstring"),
            columns: opt(arr(obj({ name: str, required: bool, type: str }))),
          }),
        ),
      }),
    ),
  }),
});

export const decodeApiErrorBody: Decoder<ApiErrorBody> = obj<ApiErrorBody>({
  code: errorCode,
  reason: str,
  message: opt(str),
  cause: opt(oneOf("AUTH", "NOT_FOUND", "NETWORK", "REF", "OTHER")),
  detail: opt(arr(obj({ field: str, code: errorCode, reason: str }))),
  validation: opt(decodeValidation),
});

const executionEvent = obj({ execution: decodeEventExecution });
const executionAttributes = obj({ execution: obj({ id: str, scenarioCount }) });
const executionDelete = obj({ execution: obj({ id: str, project: opt(str) }) });
const scenarioStateChange = obj({
  executionId: str,
  scenario: decodeEventScenario,
  feature: decodeFeature,
  executionCount: scenarioCount,
});
const scenarioAttributeValueChange = obj({
  executionId: str,
  scenario: obj({ id: str, currentStep: opt(currentStep), finishedStepCount: num }),
  step: opt(step),
  engine: opt(engineActivity),
});
const streamReset = obj<Record<string, never>>({});

export const decodeEventEnvelope: Decoder<EventEnvelope> = (value, path = "value") => {
  const { eventId, eventTime, eventType, event } = obj({
    eventId: str,
    eventTime: str,
    eventType: oneOf(...EVENT_TYPES),
    event: raw,
  })(value, path);
  const at = `${path}.event`;
  switch (eventType) {
    case "ExecutionCreateEvent":
    case "ExecutionStateChangeEvent":
      return { eventId, eventTime, eventType, event: executionEvent(event, at) };
    case "ExecutionAttributeValueChangeEvent":
      return { eventId, eventTime, eventType, event: executionAttributes(event, at) };
    case "ExecutionDeleteEvent":
      return { eventId, eventTime, eventType, event: executionDelete(event, at) };
    case "ScenarioStateChangeEvent":
      return { eventId, eventTime, eventType, event: scenarioStateChange(event, at) };
    case "ScenarioAttributeValueChangeEvent":
      return { eventId, eventTime, eventType, event: scenarioAttributeValueChange(event, at) };
    case "StreamResetEvent":
      return { eventId, eventTime, eventType, event: streamReset(event, at) };
  }
};
