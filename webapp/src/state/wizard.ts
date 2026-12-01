import { isApiError } from "../api/client";
import type {
  Collection,
  CollectionParameter,
  Entry,
  ExecutionCreate,
  Validation,
  ValidationFeature,
} from "../api/types";
import { plural } from "../lib/format";
import { parameterValueError } from "../lib/parameter-schema";

export type WizardStep = "collection" | "files" | "parameters" | "confirm";
export interface WizardState {
  step: WizardStep;
  name: string;
  // Until the user edits the name, it follows the collection's.
  nameEdited: boolean;
  tags: readonly string[];
  tagDraft: string;
  description: string;
  collection: string;
  // The names Home lists, so the name the wizard fills in is not one already taken.
  takenNames: readonly string[];
  // The parameters the collection uses, once scanned; parameters holds their values.
  scanned?: readonly CollectionParameter[];
  parameters: Readonly<Record<string, string>>;
  // The parameters the user has changed: only these show an error on leaving their input.
  changedParameters: readonly string[];
  maximumConcurrency: number;
  validation?: Validation;
  busy: boolean;
  fieldErrors: Readonly<Record<string, readonly string[]>>;
  formError?: string;
}
export type WizardAction =
  | { type: "name"; value: string }
  | { type: "description"; value: string }
  | { type: "collection"; value: string }
  | { type: "taken"; names: readonly string[] }
  | { type: "tag-draft"; value: string }
  | { type: "tag-add" }
  | { type: "tag-remove"; tag: string }
  | { type: "parameter"; name: string; value: string }
  | { type: "parameter-blur"; name: string }
  | { type: "concurrency"; value: number }
  | { type: "back" }
  | { type: "next" }
  | { type: "check" }
  | { type: "submit" }
  | { type: "validated"; validation: Validation }
  | { type: "scanned"; parameters: readonly CollectionParameter[] }
  | { type: "rejected"; error: unknown };

export const WIZARD_STEPS: readonly WizardStep[] = ["collection", "files", "parameters", "confirm"];

export const MAX_TAGS = 5;
export const MAX_DESCRIPTION = 280;
const TAG = /^[a-z0-9-]{1,32}$/;

const NOT_ANSWERING = "Sauron is not answering.";
const SHUTTING_DOWN = "Sauron is shutting down.";
const REQUIRED = "is required";

// maximumConcurrency starts at 1, as `sauron run` does.
export function initialWizard(): WizardState {
  return {
    step: "collection",
    name: "",
    nameEdited: false,
    tags: [],
    tagDraft: "",
    description: "",
    collection: "",
    takenNames: [],
    parameters: {},
    changedParameters: [],
    maximumConcurrency: 1,
    busy: false,
    fieldErrors: {},
  };
}

export function stepOfField(field: string): WizardStep {
  if (field === "maximumConcurrency" || field === "parameters" || field.startsWith("parameters.")) {
    return "parameters";
  }
  return "collection";
}

// The collection's name, or the first of "name 2", "name 3"… no listed execution has.
export function freeName(base: string, taken: readonly string[]): string {
  if (!taken.includes(base)) {
    return base;
  }
  let n = 2;
  while (taken.includes(`${base} ${n}`)) {
    n++;
  }
  return `${base} ${n}`;
}

// Why a tag cannot be added, or undefined when it can.
export function tagProblem(tag: string, tags: readonly string[]): string | undefined {
  if (tags.length >= MAX_TAGS) {
    return `At most ${MAX_TAGS} tags`;
  }
  if (!TAG.test(tag)) {
    return "A tag is 1 to 32 of a-z, 0-9 and -";
  }
  return tags.includes(tag) ? `The tag ${tag} is already there` : undefined;
}

// Whether leaving now would lose something the user chose.
export function holdsChoices(state: WizardState): boolean {
  return (
    state.collection !== "" ||
    state.name !== "" ||
    state.tags.length > 0 ||
    state.tagDraft !== "" ||
    state.description !== ""
  );
}

function without(
  errors: WizardState["fieldErrors"],
  drop: (field: string) => boolean,
): WizardState["fieldErrors"] {
  return Object.fromEntries(Object.entries(errors).filter(([field]) => !drop(field)));
}

const isTagField = (field: string): boolean => field === "tags" || field.startsWith("tags.");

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

// On the collection step, the rejection is validate's: every message is about the collection.
function rejectedValidation(state: WizardState, error: unknown): WizardState {
  const { fields, form } = errorsOf(error);
  const messages = [...Object.values(fields).flat(), ...form];
  return { ...state, busy: false, fieldErrors: { ...state.fieldErrors, collection: messages } };
}

// On the files step, a rejection is the validation's (Check again) or the parameter scan's.
function rejectedOnFiles(state: WizardState, error: unknown): WizardState {
  const { fields, form } = errorsOf(error);
  return { ...state, busy: false, formError: [...Object.values(fields).flat(), ...form].join(" ") };
}

// A parameter error no listed input can show keeps the wizard busy: the page scans again.
function rejectedCreate(state: WizardState, error: unknown): WizardState {
  const { fields, form, collectionInvalid, validation } = errorsOf(error);
  const steps = Object.keys(fields).map((field) =>
    field === "collection" && collectionInvalid && validation !== undefined
      ? "files"
      : stepOfField(field),
  );
  const earliest = WIZARD_STEPS.find((step) => steps.includes(step));
  const rejected: WizardState = {
    ...state,
    step: earliest ?? state.step,
    fieldErrors: fields,
    formError: form.length === 0 ? undefined : form.join(" "),
    validation: validation ?? state.validation,
  };
  return { ...rejected, busy: unlistedParameterErrors(rejected).length > 0 };
}

// The parameter messages no input shows: a bare parameters error, or a name the scan did not list.
export function unlistedParameterErrors(state: WizardState): readonly string[] {
  const listed = new Set((state.scanned ?? []).map((p) => `parameters.${p.name}`));
  return Object.entries(state.fieldErrors)
    .filter(([f]) => (f === "parameters" || f.startsWith("parameters.")) && !listed.has(f))
    .flatMap(([, reasons]) => reasons);
}

// What the collection step refuses before it asks the server; the server refuses the same.
function collectionErrors(state: WizardState): Record<string, string[]> {
  const errors: Record<string, string[]> = {};
  if (state.name.trim() === "") {
    errors.name = [REQUIRED];
  }
  if (state.collection === "") {
    errors.collection = ["Choose a collection"];
  }
  if ([...state.description.trim()].length > MAX_DESCRIPTION) {
    errors.description = [`At most ${MAX_DESCRIPTION} characters`];
  }
  return errors;
}

function parameterErrors(state: WizardState): Record<string, string[]> {
  const errors: Record<string, string[]> = {};
  for (const p of state.scanned ?? []) {
    const error = parameterValueError(p, parameterValue(state, p.name));
    if (error !== undefined) {
      errors[`parameters.${p.name}`] = [error];
    }
  }
  if (!Number.isInteger(state.maximumConcurrency) || state.maximumConcurrency < 1) {
    errors.maximumConcurrency = ["is a whole number of at least 1"];
  }
  return errors;
}

// A default fills only a parameter the user has not touched.
function withDefaults(
  values: WizardState["parameters"],
  scanned: readonly CollectionParameter[],
): WizardState["parameters"] {
  const defaults = scanned.flatMap((p) =>
    p.default === undefined || Object.hasOwn(values, p.name) ? [] : [[p.name, p.default]],
  );
  return { ...Object.fromEntries(defaults), ...values };
}

// The value typed, or "" for none; a name like constructor is never read off the prototype.
export function parameterValue(state: WizardState, name: string): string {
  return Object.hasOwn(state.parameters, name) ? (state.parameters[name] ?? "") : "";
}

// An error already shown, the server's included, stays.
function parameterBlurred(state: WizardState, name: string): WizardState {
  const field = `parameters.${name}`;
  const p = state.scanned?.find((s) => s.name === name);
  const error =
    p === undefined || !state.changedParameters.includes(name)
      ? undefined
      : parameterValueError(p, parameterValue(state, name));
  return error === undefined || state.fieldErrors[field] !== undefined
    ? state
    : { ...state, fieldErrors: { ...state.fieldErrors, [field]: [error] } };
}

function next(state: WizardState): WizardState {
  switch (state.step) {
    case "collection": {
      // A typed tag not yet added is added now, by the same rules.
      const tagged = addTag(state);
      const errors = collectionErrors(tagged);
      return Object.keys(errors).length > 0 || tagged.tagDraft.trim() !== ""
        ? { ...tagged, fieldErrors: { ...tagged.fieldErrors, ...errors } }
        : { ...tagged, busy: true, formError: undefined };
    }
    case "files":
      return state.validation?.state === "OK"
        ? { ...state, busy: true, formError: undefined }
        : state;
    case "parameters": {
      const errors = parameterErrors(state);
      // A server error still standing wins over the wizard's own.
      return Object.keys(errors).length > 0
        ? { ...state, fieldErrors: { ...errors, ...state.fieldErrors } }
        : { ...state, step: "confirm" };
    }
    case "confirm":
      return state;
  }
}

const previous: Readonly<Record<WizardStep, WizardStep>> = {
  collection: "collection",
  files: "collection",
  parameters: "files",
  confirm: "parameters",
};

function chooseCollection(state: WizardState, collection: string): WizardState {
  const same = collection === state.collection;
  return {
    ...state,
    collection,
    name: state.nameEdited ? state.name : freeName(collection, state.takenNames),
    // A new collection is checked, scanned and given its parameters again.
    validation: same ? state.validation : undefined,
    scanned: same ? state.scanned : undefined,
    parameters: same ? state.parameters : {},
    changedParameters: same ? state.changedParameters : [],
    fieldErrors: without(
      state.fieldErrors,
      (f) =>
        f === "collection" ||
        (!state.nameEdited && f === "name") ||
        (!same && (f === "parameters" || f.startsWith("parameters."))),
    ),
  };
}

function addTag(state: WizardState): WizardState {
  const tag = state.tagDraft.trim().toLowerCase();
  if (tag === "") {
    return state;
  }
  const problem = tagProblem(tag, state.tags);
  if (problem !== undefined) {
    return { ...state, fieldErrors: { ...state.fieldErrors, tags: [problem] } };
  }
  return {
    ...state,
    tags: [...state.tags, tag],
    tagDraft: "",
    fieldErrors: without(state.fieldErrors, isTagField),
  };
}

export function wizardReducer(state: WizardState, action: WizardAction): WizardState {
  switch (action.type) {
    case "name":
      return {
        ...state,
        name: action.value,
        nameEdited: true,
        fieldErrors: without(state.fieldErrors, (f) => f === "name"),
      };
    case "description":
      return {
        ...state,
        description: action.value,
        fieldErrors: without(state.fieldErrors, (f) => f === "description"),
      };
    case "collection":
      return state.busy ? state : chooseCollection(state, action.value);
    case "taken":
      return {
        ...state,
        takenNames: action.names,
        name:
          state.nameEdited || state.collection === ""
            ? state.name
            : freeName(state.collection, action.names),
      };
    case "tag-draft":
      return {
        ...state,
        tagDraft: action.value,
        fieldErrors: without(state.fieldErrors, (f) => f === "tags"),
      };
    case "tag-add":
      return addTag(state);
    case "tag-remove":
      return {
        ...state,
        tags: state.tags.filter((t) => t !== action.tag),
        fieldErrors: without(state.fieldErrors, isTagField),
      };
    case "parameter":
      return {
        ...state,
        parameters: { ...state.parameters, [action.name]: action.value },
        changedParameters: state.changedParameters.includes(action.name)
          ? state.changedParameters
          : [...state.changedParameters, action.name],
        fieldErrors: without(
          state.fieldErrors,
          (f) => f === "parameters" || f === `parameters.${action.name}`,
        ),
      };
    case "parameter-blur":
      return parameterBlurred(state, action.name);
    case "concurrency":
      return {
        ...state,
        maximumConcurrency: action.value,
        fieldErrors: without(state.fieldErrors, (f) => f === "maximumConcurrency"),
      };
    case "back":
      return state.busy ? state : { ...state, step: previous[state.step], formError: undefined };
    case "next":
      return state.busy ? state : next(state);
    case "check":
      return state.step === "files" && !state.busy
        ? { ...state, busy: true, formError: undefined }
        : state;
    case "submit":
      return state.step === "confirm" && !state.busy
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
    // From Files, the scan moves on; after a refused create, it rescans in place.
    case "scanned":
      return {
        ...state,
        busy: false,
        step: state.step === "files" ? "parameters" : state.step,
        scanned: action.parameters,
        parameters: withDefaults(state.parameters, action.parameters),
      };
    case "rejected":
      switch (state.step) {
        case "collection":
          return rejectedValidation(state, action.error);
        case "files":
          return rejectedOnFiles(state, action.error);
        default:
          return rejectedCreate(state, action.error);
      }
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

export function toExecutionCreate(state: WizardState): ExecutionCreate {
  const parameters = Object.fromEntries(
    (state.scanned ?? []).map((p) => [p.name, parameterValue(state, p.name)]),
  );
  const description = state.description.trim();
  return {
    name: state.name,
    collection: state.collection,
    ...(Object.keys(parameters).length > 0 ? { parameters } : {}),
    ...(state.tags.length > 0 ? { tags: [...state.tags] } : {}),
    ...(description === "" ? {} : { description }),
    maximumConcurrency: state.maximumConcurrency,
  };
}

// The messages of a field and of the fields below it, as tags.0 is below tags.
export function errorsUnder(state: WizardState, field: string): readonly string[] {
  return Object.entries(state.fieldErrors)
    .filter(([f]) => f === field || f.startsWith(`${field}.`))
    .flatMap(([, reasons]) => reasons);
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

export function filesCount(v: Validation): string {
  const features = v.feature ?? [];
  const scenarios = features.reduce((n, f) => n + f.numberOfScenarios, 0);
  return `${plural(features.length, "file", "files")}, ${plural(scenarios, "scenario", "scenarios")}`;
}

export function filesSummary(v: Validation): string {
  const features = v.feature ?? [];
  const problems = features.reduce((n, f) => n + problemsOf(f), 0);
  const failing = features.filter((f) => problemsOf(f) > 0).length;
  if (v.state === "OK" || problems === 0) {
    return `${filesCount(v)}. Every file is valid.`;
  }
  const fix = failing === 1 ? "Fix the file" : "Fix the files";
  return `${plural(problems, "problem", "problems")} in ${failing} of ${plural(features.length, "file", "files")}. ${fix}, then check again.`;
}

export const isParametersFile = (path: string): boolean =>
  path === "parameters.yaml" || path === "parameters.json";

// The parameters file holds no scenario: it counts only its problems.
export function featureText(f: ValidationFeature): string {
  const problems = problemsOf(f);
  if (problems > 0) {
    return plural(problems, "problem", "problems");
  }
  return isParametersFile(f.path) ? "" : plural(f.numberOfScenarios, "scenario", "scenarios");
}

export function filterFeatures(v: Validation, query: string): readonly ValidationFeature[] {
  const needle = query.trim().toLowerCase();
  return (v.feature ?? []).filter((f) => f.path.toLowerCase().includes(needle));
}

// The file the viewer opens first: the first with a problem, else the first.
export function firstFile(v: Validation): string | undefined {
  const features = v.feature ?? [];
  return (features.find((f) => problemsOf(f) > 0) ?? features[0])?.path;
}

export interface ProblemLine {
  type: string;
  path: string;
  line?: number;
  where: string;
  reason: string;
}

export function problemLines(v: Validation): readonly ProblemLine[] {
  return (v.feature ?? []).flatMap((f) =>
    (f.problem ?? []).map((p) => ({
      type: p.type,
      path: f.path,
      ...(p.line === undefined ? {} : { line: p.line }),
      where: p.line === undefined ? f.path : `${f.path}:${p.line}`,
      reason: p.reason,
    })),
  );
}

// The lines of one file that hold a problem.
export function problemLinesOf(v: Validation, path: string): readonly number[] {
  return problemLines(v).flatMap((p) => (p.path === path && p.line !== undefined ? [p.line] : []));
}
