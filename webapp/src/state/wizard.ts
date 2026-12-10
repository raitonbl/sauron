import { isApiError } from "../api/client";
import type {
  Execution,
  ExecutionCreate,
  Preset,
  ProjectParameter,
  Validation,
} from "../api/types";
import { plural } from "../lib/format";
import { parameterValueError } from "../lib/parameter-schema";
import { fieldErrorsOf } from "../lib/project";
import {
  fileCheck,
  reconcile,
  type Selection,
  scenarioChecked,
  scopeLock,
  scopeProblems,
  selectEverything,
  selectionEntries,
  selectionOfEntries,
  toggleFile,
  toggleScenario,
} from "./files";

export type WizardStep = "scope" | "parameters" | "confirm";
// The finished execution a retry copies. Its entries become the selection once the project is
// opened; its tags are not copied, as the wizard has no tags input to show them.
export interface WizardRetry {
  id: string;
  name: string;
  scenario: readonly string[];
  // Set once the project is opened: the entries it no longer has, the ones it still has in the
  // source's order, and the selection they made.
  dropped?: readonly string[];
  kept?: readonly string[];
  seeded?: Selection;
}
export interface WizardState {
  step: WizardStep;
  project: string;
  name: string;
  // Until the user edits the name, it follows the project's.
  nameEdited: boolean;
  description: string;
  // The names of the project's kept executions, so the name the wizard fills in is not taken.
  takenNames: readonly string[];
  // What the project was fetched at, and its files at that commit; a local project has no commit.
  commit?: string;
  validation?: Validation;
  selection: Selection;
  // The parameters the selected scenarios use, and the project's presets with the selected
  // scenarios each names, once scanned. parameters holds the values typed: a blank one is not sent,
  // so each scenario keeps its preset's value, else the shared value, else the default.
  scanned?: readonly ProjectParameter[];
  presets?: readonly Preset[];
  // The selected scenarios as the presets count them (X-Scenario-Count), when the server gave it.
  presetScenarioCount?: number;
  // Why the presets could not be read: the parameters step still shows, without them.
  presetsError?: unknown;
  parameters: Readonly<Record<string, string>>;
  // The parameters the user has changed: only these show an error on leaving their input.
  changedParameters: readonly string[];
  maximumConcurrency: number;
  busy: boolean;
  fieldErrors: Readonly<Record<string, readonly string[]>>;
  formError?: string;
  retry?: WizardRetry;
}
export type WizardAction =
  | { type: "name"; value: string }
  | { type: "description"; value: string }
  | { type: "taken"; names: readonly string[] }
  | { type: "opened"; commit?: string; validation: Validation }
  | { type: "select-all"; on: boolean }
  | { type: "select-file"; path: string }
  | { type: "select-scenario"; path: string; name: string }
  // Selects every scenario the filters show; a file shown whole is selected whole.
  | { type: "select-shown"; shown: readonly { path: string; scenarios: readonly string[] }[] }
  // Selects the scenarios the filters show and nothing else.
  | { type: "select-only"; shown: readonly { path: string; scenarios: readonly string[] }[] }
  | { type: "parameter"; name: string; value: string }
  | { type: "parameter-blur"; name: string }
  | { type: "concurrency"; value: number }
  | { type: "back" }
  | { type: "next" }
  | { type: "check" }
  | { type: "submit" }
  | {
      type: "scanned";
      parameters: readonly ProjectParameter[];
      presets?: readonly Preset[];
      presetScenarioCount?: number;
      presetsError?: unknown;
    }
  | { type: "rejected"; error: unknown };

export const WIZARD_STEPS: readonly WizardStep[] = ["scope", "parameters", "confirm"];

export const MAX_DESCRIPTION = 280;

const NOT_ANSWERING = "Sauron is not answering.";
const SHUTTING_DOWN = "Sauron is shutting down.";
const COMMIT_CHANGED =
  "The project changed after it was fetched. Open New execution again to run its latest commit.";
const REQUIRED = "is required";

// maximumConcurrency starts at 1, as `sauron run` does. A retry starts from the values its source
// was given, so they override every scenario again.
export function initialWizard(project: string, source?: Execution): WizardState {
  const fresh: WizardState = {
    step: "scope",
    project,
    name: project,
    nameEdited: false,
    description: "",
    takenNames: [],
    selection: {},
    parameters: {},
    changedParameters: [],
    maximumConcurrency: 1,
    busy: false,
    fieldErrors: {},
  };
  return source === undefined
    ? fresh
    : {
        ...fresh,
        name: source.name,
        description: source.description ?? "",
        parameters: givenValues(source),
        maximumConcurrency: Math.max(1, source.maximumConcurrency),
        retry: { id: source.id, name: source.name, scenario: source.scenario },
      };
}

// The values the source was given. It keeps only what its scenarios read, so a value its scenarios
// with no preset read and a preset's scenarios read otherwise came from that preset, not the request:
// resent, it would override the preset.
function givenValues(source: Execution): Record<string, string> {
  const presets = Object.values(source.presetParameters ?? {});
  return Object.fromEntries(
    Object.entries(source.parameters ?? {}).filter(([name, value]) =>
      presets.every((values) => !Object.hasOwn(values, name) || values[name] === value),
    ),
  );
}

// The presets the selected scenarios name that set the parameter, each with its value.
export function presetValues(
  state: WizardState,
  name: string,
): readonly { preset: string; value: string }[] {
  return (state.presets ?? []).flatMap((preset) => {
    const set = preset.parameters.find((p) => p.name === name);
    return preset.numberOfScenarios > 0 && set !== undefined
      ? [{ preset: preset.name, value: set.resolvedValue }]
      : [];
  });
}

// Whether a scenario has a value when none is typed: from a preset, the shared value or the default.
export function parameterCovered(state: WizardState, p: ProjectParameter): boolean {
  return p.value !== undefined || p.default !== undefined || presetValues(state, p.name).length > 0;
}

// Why the value typed is refused; a blank one is refused only when nothing else gives one.
function typedValueError(state: WizardState, p: ProjectParameter): string | undefined {
  const value = parameterValue(state, p.name);
  return value.trim() === "" && parameterCovered(state, p)
    ? undefined
    : parameterValueError(p, value);
}

export function stepOfField(field: string): WizardStep {
  if (field === "maximumConcurrency" || field === "parameters" || field.startsWith("parameters.")) {
    return "parameters";
  }
  return "scope";
}

// The project's name (a retry's source's), or the first of "name 2", "name 3"… no kept execution has.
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

// Whether leaving now would lose something the user chose.
export function holdsChoices(state: WizardState): boolean {
  return state.nameEdited || state.description !== "" || state.step !== "scope";
}

function without(
  errors: WizardState["fieldErrors"],
  drop: (field: string) => boolean,
): WizardState["fieldErrors"] {
  return Object.fromEntries(Object.entries(errors).filter(([field]) => !drop(field)));
}

interface Errors {
  fields: Record<string, string[]>;
  form: string[];
  commitChanged: boolean;
  validation?: Validation;
}

function errorsOf(error: unknown): Errors {
  const errors: Errors = { fields: {}, form: [], commitChanged: false };
  if (!isApiError(error)) {
    errors.form.push(NOT_ANSWERING);
    return errors;
  }
  const { code, reason, message, detail = [], validation } = error.body;
  errors.validation = validation;
  if (code === "SHUTTING_DOWN") {
    errors.form.push(SHUTTING_DOWN);
    return errors;
  }
  if (code === "COMMIT_CHANGED") {
    errors.commitChanged = true;
    errors.form.push(COMMIT_CHANGED);
    return errors;
  }
  if (detail.length === 0) {
    errors.form.push(message === undefined ? reason : `${reason}: ${message}`);
  }
  errors.fields = fieldErrorsOf(error);
  return errors;
}

// On the scope step, a rejection is the fetch's or the validation's or the parameter scan's.
function rejectedOnScope(state: WizardState, error: unknown): WizardState {
  const { fields, form } = errorsOf(error);
  return { ...state, busy: false, formError: [...Object.values(fields).flat(), ...form].join(" ") };
}

// A parameter error no listed input can show keeps the wizard busy: the page scans again.
function rejectedCreate(state: WizardState, error: unknown): WizardState {
  const { fields, form, commitChanged, validation } = errorsOf(error);
  const steps = Object.keys(fields).map(stepOfField);
  const earliest = WIZARD_STEPS.find((step) => steps.includes(step));
  const rejected: WizardState = {
    ...state,
    step: commitChanged ? "scope" : (earliest ?? state.step),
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

// What the scope step refuses before it asks the server; the server refuses the same.
function scopeErrors(state: WizardState): Record<string, string[]> {
  const errors: Record<string, string[]> = {};
  if (state.name.trim() === "") {
    errors.name = [REQUIRED];
  }
  if ([...state.description.trim()].length > MAX_DESCRIPTION) {
    errors.description = [`At most ${MAX_DESCRIPTION} characters`];
  }
  if (state.validation === undefined) {
    errors.scenario = ["The project is not fetched yet"];
  } else {
    const lock = scopeLock(state.validation, state.selection);
    if (lock !== undefined) {
      errors.scenario = [lock];
    }
  }
  return errors;
}

// Why Next is locked on the step shown, written beside it; nothing while the project is not opened.
export function nextLock(state: WizardState): string | undefined {
  if (state.step === "scope") {
    return state.validation === undefined
      ? undefined
      : scopeLock(state.validation, state.selection);
  }
  if (state.step !== "parameters") {
    return undefined;
  }
  const missing = (state.scanned ?? []).filter(
    (p) => parameterValue(state, p.name).trim() === "" && !parameterCovered(state, p),
  ).length;
  return missing === 0
    ? undefined
    : `${plural(missing, "parameter", "parameters")} still ${missing === 1 ? "needs" : "need"} a value`;
}

function parameterErrors(state: WizardState): Record<string, string[]> {
  const errors: Record<string, string[]> = {};
  for (const p of state.scanned ?? []) {
    const error = typedValueError(state, p);
    if (error !== undefined) {
      errors[`parameters.${p.name}`] = [error];
    }
  }
  if (!Number.isInteger(state.maximumConcurrency) || state.maximumConcurrency < 1) {
    errors.maximumConcurrency = ["is a whole number of at least 1"];
  }
  return errors;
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
      : typedValueError(state, p);
  return error === undefined || state.fieldErrors[field] !== undefined
    ? state
    : { ...state, fieldErrors: { ...state.fieldErrors, [field]: [error] } };
}

function next(state: WizardState): WizardState {
  switch (state.step) {
    case "scope": {
      const errors = scopeErrors(state);
      return Object.keys(errors).length > 0
        ? { ...state, fieldErrors: { ...state.fieldErrors, ...errors } }
        : { ...state, busy: true, formError: undefined };
    }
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
  scope: "scope",
  parameters: "scope",
  confirm: "parameters",
};

// A choice of files answers whatever was said about the scope before.
function selected(state: WizardState, selection: Selection): WizardState {
  return {
    ...state,
    selection,
    fieldErrors: without(state.fieldErrors, (f) => f === "scenario"),
  };
}

function featureOf(state: WizardState, path: string) {
  return state.validation?.feature?.find((f) => f.path === path);
}

function selectedShown(
  state: WizardState,
  shown: readonly { path: string; scenarios: readonly string[] }[],
  from: Selection = state.selection,
): WizardState {
  let selection = from;
  for (const { path, scenarios } of shown) {
    const f = featureOf(state, path);
    if (f === undefined) {
      continue;
    }
    if (scenarios.length === (f.scenario ?? []).length) {
      if (fileCheck(selection, f) !== "all") {
        selection = toggleFile(selection, f);
      }
      continue;
    }
    for (const name of scenarios) {
      if (!scenarioChecked(selection, f, name)) {
        selection = toggleScenario(selection, f, name);
      }
    }
  }
  return selection === state.selection ? state : selected(state, selection);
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
    case "taken":
      return {
        ...state,
        takenNames: action.names,
        name: state.nameEdited
          ? state.name
          : freeName(state.retry?.name ?? state.project, action.names),
      };
    case "opened": {
      // A new commit is scanned again when the user moves on.
      const sameCommit = action.commit === state.commit;
      const first = state.validation === undefined;
      const retried =
        first && state.retry !== undefined
          ? selectionOfEntries(state.retry.scenario, action.validation)
          : undefined;
      return {
        ...state,
        busy: false,
        commit: action.commit,
        validation: action.validation,
        selection:
          retried?.selection ??
          (first
            ? selectEverything(action.validation)
            : reconcile(state.selection, action.validation)),
        retry:
          retried === undefined || state.retry === undefined
            ? state.retry
            : {
                ...state.retry,
                dropped: retried.dropped,
                kept: state.retry.scenario.filter((e) => !retried.dropped.includes(e)),
                seeded: retried.selection,
              },
        scanned: sameCommit ? state.scanned : undefined,
        presets: sameCommit ? state.presets : undefined,
        presetScenarioCount: sameCommit ? state.presetScenarioCount : undefined,
        presetsError: sameCommit ? state.presetsError : undefined,
        formError: undefined,
        fieldErrors: without(state.fieldErrors, (f) => f === "scenario"),
      };
    }
    case "select-all":
      return state.validation === undefined || state.busy
        ? state
        : selected(state, selectEverything(state.validation, action.on));
    case "select-file": {
      const f = featureOf(state, action.path);
      return f === undefined || state.busy
        ? state
        : selected(state, toggleFile(state.selection, f));
    }
    case "select-scenario": {
      const f = featureOf(state, action.path);
      return f === undefined || state.busy
        ? state
        : selected(state, toggleScenario(state.selection, f, action.name));
    }
    case "select-shown":
      return state.busy ? state : selectedShown(state, action.shown);
    case "select-only":
      return state.busy || state.validation === undefined
        ? state
        : selectedShown(state, action.shown, selectEverything(state.validation, false));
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
      return state.step === "scope" && !state.busy
        ? { ...state, busy: true, formError: undefined }
        : state;
    case "submit":
      return state.step === "confirm" && !state.busy
        ? { ...state, busy: true, formError: undefined }
        : state;
    // From the scope, the scan moves on; after a refused create, it rescans in place.
    case "scanned":
      return {
        ...state,
        busy: false,
        step: state.step === "scope" ? "parameters" : state.step,
        scanned: action.parameters,
        presets: action.presets,
        presetScenarioCount: action.presetScenarioCount,
        presetsError: action.presetsError,
      };
    case "rejected":
      return state.step === "scope"
        ? rejectedOnScope(state, action.error)
        : rejectedCreate(state, action.error);
  }
}

// The steps the indicator marks as holding a problem.
export function stepsWithErrors(state: WizardState): ReadonlySet<WizardStep> {
  const steps = new Set<WizardStep>(Object.keys(state.fieldErrors).map(stepOfField));
  if (
    state.validation !== undefined &&
    scopeProblems(state.validation, state.selection).blocking.length > 0
  ) {
    steps.add("scope");
  }
  return steps;
}

// A retry whose selection is still the one its source's entries made sends those entries as the
// source wrote them, in its order, instead of their shortest equivalent.
function untouchedRetry(state: WizardState): boolean {
  const seeded = state.retry?.seeded;
  return seeded !== undefined && sameSelection(seeded, state.selection);
}

function sameSelection(a: Selection, b: Selection): boolean {
  const key = (s: Selection): string =>
    JSON.stringify(
      Object.keys(s)
        .sort()
        .map((k) => {
          const v = s[k];
          return [k, v === true ? true : [...(v ?? [])].sort()];
        }),
    );
  return key(a) === key(b);
}

export function toExecutionCreate(state: WizardState): ExecutionCreate {
  const parameters = Object.fromEntries(
    (state.scanned ?? []).flatMap((p) => {
      const value = parameterValue(state, p.name);
      return value.trim() === "" ? [] : [[p.name, value]];
    }),
  );
  const description = state.description.trim();
  const scenario =
    state.validation === undefined
      ? []
      : untouchedRetry(state)
        ? (state.retry?.kept ?? [])
        : (selectionEntries(state.selection, state.validation) ?? []);
  return {
    name: state.name,
    project: state.project,
    ...(state.commit === undefined ? {} : { commit: state.commit }),
    ...(scenario.length > 0 ? { scenario: [...scenario] } : {}),
    ...(Object.keys(parameters).length > 0 ? { parameters } : {}),
    ...(description === "" ? {} : { description }),
    maximumConcurrency: state.maximumConcurrency,
  };
}

// The messages of a field and of the fields below it, as parameters.x is below parameters.
export function errorsUnder(state: WizardState, field: string): readonly string[] {
  return Object.entries(state.fieldErrors)
    .filter(([f]) => f === field || f.startsWith(`${field}.`))
    .flatMap(([, reasons]) => reasons);
}
