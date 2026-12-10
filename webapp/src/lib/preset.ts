import type { Preset, ProjectParameter } from "../api/types";

// The server's rule for a preset's name.
const NAME = /^[a-z0-9_][a-z0-9_-]*$/;

// Why a preset cannot take the name, with a name that it can take, or undefined when it can.
// taken holds the project's other presets.
export function presetNameError(name: string, taken: readonly string[]): string | undefined {
  if (name === "" || (NAME.test(name) && !taken.includes(name))) {
    return undefined;
  }
  if (NAME.test(name)) {
    return `The project already has a preset named ${name}. Give this one another name.`;
  }
  const near = name
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  const rule = "A name uses lower-case letters, digits, dashes and underscores.";
  return near === "" ? rule : `${rule} Try ${near}.`;
}

// The file a preset of the name is saved as: a preset renamed keeps its format.
export function presetFile(name: string, preset?: Preset): string {
  if (preset !== undefined && name === preset.name) {
    return preset.file;
  }
  const extension = preset?.file.endsWith(".json") === true ? "json" : "yaml";
  return `${name === "" ? "<name>" : name}.preset.${extension}`;
}

// The presets whose name, or the name of a parameter they set, holds the text.
export function filterPresets(presets: readonly Preset[], query: string): readonly Preset[] {
  const needle = query.trim().toLowerCase();
  return presets.filter(
    (p) =>
      p.name.toLowerCase().includes(needle) ||
      p.parameters.some((v) => v.name.toLowerCase().includes(needle)),
  );
}

const SOURCES: Readonly<Record<NonNullable<ProjectParameter["valueSource"]>, string>> = {
  values: "from values.yaml",
  web: "saved in the web app",
  default: "the default in index.yaml",
};

// Where the value a scenario reads comes from when an execution gives none, in words.
export function valueSourceText(p: ProjectParameter): string | undefined {
  return p.valueSource === undefined ? undefined : SOURCES[p.valueSource];
}
