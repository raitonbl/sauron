import type { Entry, EntryValue, Info, Plugin } from "../api/types";
import { durationText } from "./format";

export interface ConfigurationRow {
  key: string;
  label: string;
  entry: Entry;
  // Said beside the value, in place of the key's note.
  note?: string;
}
export interface ConfigurationSection {
  title: string;
  rows: ConfigurationRow[];
}

// The prefix a section strips from a key, or undefined when the key is not the section's.
type Prefix = (key: string) => string | undefined;

const startsWith =
  (prefix: string): Prefix =>
  (key) =>
    key.startsWith(prefix) ? prefix : undefined;

// `engines.<name>.` is the selected engine's: its name is not part of the label.
const engine: Prefix = (key) => {
  const named = /^engines\.[^.]+\./.exec(key);
  return named?.[0] ?? startsWith("engine.")(key);
};

const scenarios: Prefix = (key) =>
  key.startsWith("execution.commands.") ? undefined : startsWith("execution.")(key);

// `fields` orders a section's rows and labels them, by the key without its prefix; the rest follow.
interface SectionSpec {
  title: string;
  prefix: Prefix;
  fields?: Readonly<Record<string, string>>;
}

const SECTIONS: readonly SectionSpec[] = [
  {
    title: "Repository",
    prefix: startsWith("repository."),
    fields: { kind: "Kind", url: "URL", token: "Token" },
  },
  {
    title: "Engine",
    prefix: engine,
    fields: {
      name: "Name",
      kind: "Kind",
      url: "URL",
      namespace: "Namespace",
      refParameter: "Ref parameter",
      // `$ref: repository`: the engine is the repository's own CI.
      $ref: "Same as",
      token: "Token",
    },
  },
  {
    title: "Scenarios",
    prefix: scenarios,
    fields: {
      scenario_timeout: "Timeout",
      "post_execution_cleanup.enabled": "Cleanup after a scenario",
    },
  },
  {
    title: "Commands",
    prefix: startsWith("execution.commands."),
    fields: { environment: "Environment variables passed", max_output: "Largest output kept" },
  },
  { title: "Package registries", prefix: startsWith("registries.") },
  {
    title: "Storage",
    prefix: (key) => startsWith("storage.")(key) ?? startsWith("web.execution_cache.")(key),
    fields: {
      home: "Home directory",
      number_of_records: "Executions kept",
      // Shown alone only when the count is absent; with it, the count's note says the age.
      maximum_duration: "Kept for",
    },
  },
  { title: "Web app", prefix: startsWith("web.") },
  { title: "Other", prefix: () => "" },
];

const REGISTRY_FIELDS: Readonly<Record<string, string>> = {
  server: "Server",
  provider: "Provider",
  platform: "Platform",
  pull_wait: "Pull wait",
  client: "Client",
  max_attempts: "Max attempts",
  backoff: "Backoff",
};

const REGISTRY_TITLES: Readonly<Record<string, string>> = {
  maven: "Maven",
  npm: "npm",
  container: "Container",
};

const WORDS: Readonly<Record<string, string>> = { url: "URL" };

// A readable label for a key no section names: `ref_parameter` and `refParameter` → "Ref parameter".
export function readableLabel(key: string): string {
  const label = key
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .split(/[._\s]/)
    .filter((w) => w !== "")
    .map((w) => WORDS[w.toLowerCase()] ?? w.toLowerCase())
    .join(" ");
  return label.charAt(0).toUpperCase() + label.slice(1);
}

const BYTE_KEYS = new Set(["execution.commands.max_output"]);
const DURATION_KEYS = new Set(["web.execution_cache.maximum_duration"]);

// What a row says beside its value.
export const NOTES: Readonly<Record<string, string>> = {
  "execution.commands.environment": "Names only. Their values are never shown.",
  "storage.home":
    "Set by SAURON_HOME. Every project, local or Git, is a folder in its projects folder; executions and their reports are kept beside them.",
  "web.execution_cache.number_of_records": "For each project. The oldest is removed first.",
  "web.execution_cache.maximum_duration": "After an execution finished.",
};

function bytes(n: number): string {
  const units = ["B", "KiB", "MiB", "GiB"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${Number.isInteger(n) ? n : n.toFixed(1)} ${units[i]}`;
}

// The text of a scalar value; booleans and lists are drawn, not written.
export function formatValue(value: EntryValue | undefined, key = ""): string {
  if (value === undefined) {
    return "—";
  }
  if (typeof value === "number" && BYTE_KEYS.has(key)) {
    return bytes(value);
  }
  if (typeof value === "string" && DURATION_KEYS.has(key)) {
    return durationText(value);
  }
  return String(value);
}

// The rows ordered by `fields`, the rest after them in the API's order.
function ordered(
  entries: readonly { entry: Entry; rest: string }[],
  fields: Readonly<Record<string, string>>,
): ConfigurationRow[] {
  const order = Object.keys(fields);
  const rank = (rest: string): number => {
    const i = order.indexOf(rest);
    return i === -1 ? order.length : i;
  };
  return [...entries]
    .sort((a, b) => rank(a.rest) - rank(b.rest))
    .map(({ entry, rest }) => ({
      key: entry.key,
      label: fields[rest] ?? readableLabel(rest),
      entry,
    }));
}

// Adds what /configuration leaves out but /info knows: the engine's name, the kinds and the home.
export function withInfo(entries: readonly Entry[], info: Info): Entry[] {
  const keys = new Set(entries.map((e) => e.key));
  const { name = "", kind = "" } = info.engine;
  const extra: Entry[] = [
    { key: "storage.home", value: info.home },
    { key: "repository.kind", value: info.repository.kind ?? "" },
    ...(name === ""
      ? []
      : [
          { key: `engines.${name}.name`, value: name },
          { key: `engines.${name}.kind`, value: kind },
        ]),
  ].filter((e) => e.value !== "" && !keys.has(e.key));
  return [...entries, ...extra];
}

// Every entry lands in exactly one section, "Other" catching the keys no section claims.
export function groupEntries(entries: readonly Entry[]): ConfigurationSection[] {
  const claimed = new Map<string, { entry: Entry; rest: string }[]>();
  for (const entry of entries) {
    for (const section of SECTIONS) {
      const prefix = section.prefix(entry.key);
      if (prefix !== undefined) {
        const row = { entry, rest: entry.key.slice(prefix.length) };
        claimed.set(section.title, [...(claimed.get(section.title) ?? []), row]);
        break;
      }
    }
  }
  return SECTIONS.flatMap(({ title, fields }) => {
    const rows = claimed.get(title);
    return rows === undefined ? [] : [{ title, rows: retentionAsOne(ordered(rows, fields ?? {})) }];
  });
}

const KEPT = "web.execution_cache.number_of_records";
const KEPT_FOR = "web.execution_cache.maximum_duration";

// How many executions are kept and for how long are one rule, so one row: the age is in its note.
function retentionAsOne(rows: ConfigurationRow[]): ConfigurationRow[] {
  const age = rows.find((r) => r.key === KEPT_FOR)?.entry;
  if (age === undefined || !("value" in age) || !rows.some((r) => r.key === KEPT)) {
    return rows;
  }
  const note = `For each project, and none older than ${formatValue(age.value, KEPT_FOR)} after it finished. The oldest is removed first.`;
  return rows.filter((r) => r.key !== KEPT_FOR).map((r) => (r.key === KEPT ? { ...r, note } : r));
}

// `registries.<name>.<field>` grouped by registry: the known ones in REGISTRY_TITLES' order, then the rest by name.
export function groupRegistries(rows: readonly ConfigurationRow[]): ConfigurationSection[] {
  const byName = new Map<string, { entry: Entry; rest: string }[]>();
  for (const row of rows) {
    const [name = "", ...field] = row.key.replace(/^registries\./, "").split(".");
    byName.set(name, [...(byName.get(name) ?? []), { entry: row.entry, rest: field.join(".") }]);
  }
  const known = Object.keys(REGISTRY_TITLES);
  const rank = (name: string): number =>
    known.includes(name) ? known.indexOf(name) : known.length;
  const sorted = [...byName].sort(([a], [b]) => rank(a) - rank(b) || (a < b ? -1 : a > b ? 1 : 0));
  return sorted.map(([name, entries]) => ({
    title: REGISTRY_TITLES[name] ?? readableLabel(name),
    rows: ordered(entries, REGISTRY_FIELDS),
  }));
}

export function selectPlugins(plugins: readonly Plugin[], query: string): Plugin[] {
  const q = query.trim().toLowerCase();
  return plugins.filter((p) =>
    [p.id, p.name ?? "", p.description ?? "", p.kind ?? ""].some((f) =>
      f.toLowerCase().includes(q),
    ),
  );
}
