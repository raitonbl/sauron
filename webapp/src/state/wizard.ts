import { isApiError } from "../api/client";
import type {
  Collection,
  Entry,
  ExecutionCreate,
  Info,
  Validation,
  ValidationFeature,
} from "../api/types";
import { plural } from "../lib/format";

export type WizardStep = "details" | "files" | "configuration";
export interface Parameter {
  key: string;
  value: string;
}
export interface WizardState {
  step: WizardStep;
  name: string;
  collection: string;
  reportDirectory: string;
  parameters: readonly Parameter[];
  maximumConcurrency: number;
  validation?: Validation;
  busy: boolean;
  fieldErrors: Readonly<Record<string, readonly string[]>>;
  formError?: string;
}
export type WizardAction =
  | { type: "edit"; field: "name" | "collection" | "reportDirectory"; value: string }
  | { type: "parameter-add" }
  | { type: "parameter-edit"; index: number; parameter: Parameter }
  | { type: "parameter-remove"; index: number }
  | { type: "concurrency"; value: number }
  | { type: "back" }
  | { type: "next" }
  | { type: "submit" }
  | { type: "validated"; validation: Validation }
  | { type: "rejected"; error: unknown };

export const WIZARD_STEPS: readonly WizardStep[] = ["details", "files", "configuration"];

const NOT_ANSWERING = "Sauron is not answering.";
const SHUTTING_DOWN = "Sauron is shutting down.";

// maximumConcurrency starts at 1, as `sauron run` does.
export function initialWizard(_info: Info): WizardState {
  return {
    step: "details",
    name: "",
    collection: "",
    reportDirectory: "",
    parameters: [],
    maximumConcurrency: 1,
    busy: false,
    fieldErrors: {},
  };
}

export function stepOfField(field: string): WizardStep {
  return field === "maximumConcurrency" ? "configuration" : "details";
}

function without(
  errors: WizardState["fieldErrors"],
  drop: (field: string) => boolean,
): WizardState["fieldErrors"] {
  return Object.fromEntries(Object.entries(errors).filter(([field]) => !drop(field)));
}

const isParameterField = (field: string): boolean =>
  field === "parameters" || field.startsWith("parameters.");

interface Errors {
  fields: Record<string, string[]>;
  form: string[];
  collectionInvalid: boolean;
  validation?: Validation;
}

function errorsOf(error: unknown): Errors {
  const errors: Errors = { fields: {}, form: [], collectionInvalid: false };
  if (!isApiError(error)) {
    errors.form.push(NOT_ANSWERING);
    return errors;
  }
  const { code, reason, detail = [], validation } = error.body;
  errors.validation = validation;
  if (code === "SHUTTING_DOWN") {
    errors.form.push(SHUTTING_DOWN);
    return errors;
  }
  if (detail.length === 0) {
    errors.form.push(reason);
  }
  for (const d of detail) {
    if (d.field === undefined) {
      errors.form.push(d.reason);
      continue;
    }
    errors.fields[d.field] = [...(errors.fields[d.field] ?? []), d.reason];
    if (d.field === "collection" && d.code === "INVALID_COLLECTION") {
      errors.collectionInvalid = true;
    }
  }
  return errors;
}

// Details is the only step that calls validate, so a rejection there is validate's: every message
// is about the collection.
function rejectedValidation(state: WizardState, error: unknown): WizardState {
  const { fields, form } = errorsOf(error);
  const messages = [...Object.values(fields).flat(), ...form];
  return { ...state, busy: false, fieldErrors: { ...state.fieldErrors, collection: messages } };
}

function rejectedCreate(state: WizardState, error: unknown): WizardState {
  const { fields, form, collectionInvalid, validation } = errorsOf(error);
  const steps = Object.keys(fields).map((field) =>
    field === "collection" && collectionInvalid && validation !== undefined
      ? "files"
      : stepOfField(field),
  );
  const earliest = WIZARD_STEPS.find((step) => steps.includes(step));
  return {
    ...state,
    busy: false,
    step: earliest ?? state.step,
    fieldErrors: fields,
    formError: form.length === 0 ? undefined : form.join(" "),
    validation: validation ?? state.validation,
  };
}

// The fields the server refuses as "is required" when blank; it trims the name.
function requiredErrors(state: WizardState): Record<string, string[]> {
  const blank = (["name", "reportDirectory"] as const).filter((f) => state[f].trim() === "");
  return Object.fromEntries(blank.map((f) => [f, ["is required"]]));
}

// Next on details always validates, so the files step shows the collection's problems; a blank
// required field is flagged on details and holds Start back instead.
function next(state: WizardState): WizardState {
  switch (state.step) {
    case "details":
      return {
        ...state,
        busy: true,
        formError: undefined,
        fieldErrors: { ...state.fieldErrors, ...requiredErrors(state) },
      };
    case "files":
      return state.validation?.state === "OK" ? { ...state, step: "configuration" } : state;
    case "configuration":
      return state;
  }
}

const previous: Readonly<Record<WizardStep, WizardStep>> = {
  details: "details",
  files: "details",
  configuration: "files",
};

export function wizardReducer(state: WizardState, action: WizardAction): WizardState {
  switch (action.type) {
    case "edit":
      return {
        ...state,
        [action.field]: action.value,
        fieldErrors: without(state.fieldErrors, (f) => f === action.field),
      };
    case "parameter-add":
      return { ...state, parameters: [...state.parameters, { key: "", value: "" }] };
    case "parameter-edit":
      return {
        ...state,
        parameters: state.parameters.map((p, i) => (i === action.index ? action.parameter : p)),
        fieldErrors: without(state.fieldErrors, isParameterField),
      };
    case "parameter-remove":
      return {
        ...state,
        parameters: state.parameters.filter((_, i) => i !== action.index),
        fieldErrors: without(state.fieldErrors, isParameterField),
      };
    case "concurrency":
      return {
        ...state,
        maximumConcurrency: action.value,
        fieldErrors: without(state.fieldErrors, (f) => f === "maximumConcurrency"),
      };
    case "back":
      return state.busy ? state : { ...state, step: previous[state.step] };
    case "next":
      return state.busy ? state : next(state);
    case "submit":
      return state.step === "configuration" && !state.busy
        ? { ...state, busy: true, formError: undefined }
        : state;
    case "validated":
      // A fresh validation answers whatever was said about the collection before.
      return {
        ...state,
        busy: false,
        step: "files",
        validation: action.validation,
        fieldErrors: without(state.fieldErrors, (f) => f === "collection"),
      };
    case "rejected":
      return state.step === "details"
        ? rejectedValidation(state, action.error)
        : rejectedCreate(state, action.error);
  }
}

// The steps the indicator marks as holding a problem.
export function stepsWithErrors(state: WizardState): ReadonlySet<WizardStep> {
  const steps = new Set<WizardStep>(Object.keys(state.fieldErrors).map(stepOfField));
  if (state.validation?.state === "INVALID") {
    steps.add("files");
  }
  return steps;
}

export function canStart(state: WizardState): boolean {
  return (
    !state.busy &&
    state.validation?.state === "OK" &&
    Object.keys(requiredErrors(state)).length === 0 &&
    Number.isInteger(state.maximumConcurrency) &&
    state.maximumConcurrency >= 1
  );
}

export function toExecutionCreate(state: WizardState): ExecutionCreate {
  const parameters = Object.fromEntries(
    state.parameters.filter((p) => p.key !== "").map((p) => [p.key, p.value]),
  );
  return {
    name: state.name,
    collection: state.collection,
    reportDirectory: state.reportDirectory,
    ...(Object.keys(parameters).length > 0 ? { parameters } : {}),
    maximumConcurrency: state.maximumConcurrency,
  };
}

export function filterCollections(
  collections: readonly Collection[],
  query: string,
): readonly Collection[] {
  const needle = query.trim().toLowerCase();
  return collections.filter((c) => c.name.toLowerCase().includes(needle));
}

export function workDirectoryOf(entries: readonly Entry[]): string | undefined {
  const entry = entries.find((e) => e.key === "web.work_directory");
  return entry !== undefined && "value" in entry && typeof entry.value === "string"
    ? entry.value
    : undefined;
}

const problemsOf = (f: ValidationFeature): number => f.problem?.length ?? 0;

export function filesSummary(v: Validation): string {
  const features = v.feature ?? [];
  const scenarios = features.reduce((n, f) => n + f.numberOfScenarios, 0);
  const valid = features.filter((f) => problemsOf(f) === 0).length;
  const validText = valid === 1 ? "1 file is valid." : `${valid} files are valid.`;
  return `${plural(features.length, "file", "files")}, ${plural(scenarios, "scenario", "scenarios")}. ${validText}`;
}

export function featureText(f: ValidationFeature): string {
  const scenarios = plural(f.numberOfScenarios, "scenario", "scenarios");
  const problems = problemsOf(f);
  return problems === 0 ? scenarios : `${scenarios}, ${plural(problems, "error", "errors")}`;
}

export function filterFeatures(v: Validation, query: string): readonly ValidationFeature[] {
  const needle = query.trim().toLowerCase();
  return (v.feature ?? []).filter((f) => f.path.toLowerCase().includes(needle));
}

export interface ProblemLine {
  where: string;
  reason: string;
}

export function problemLines(v: Validation): readonly ProblemLine[] {
  return (v.feature ?? []).flatMap((f) =>
    (f.problem ?? []).map((p) => ({
      where: p.line === undefined ? f.path : `${f.path}:${p.line}`,
      reason: p.reason,
    })),
  );
}

export function problemsHeading(v: Validation): string {
  const features = v.feature ?? [];
  const problems = features.reduce((n, f) => n + problemsOf(f), 0);
  const files = features.filter((f) => problemsOf(f) > 0).length;
  return `${plural(problems, "validation error", "validation errors")} in ${plural(files, "file", "files")}`;
}
