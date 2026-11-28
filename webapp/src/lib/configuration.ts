import type { Entry, EntryValue, Plugin } from "../api/types";

export interface ConfigurationRow {
  key: string;
  label: string;
  entry: Entry;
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

const SECTIONS: readonly { title: string; prefix: Prefix }[] = [
  { title: "Repository", prefix: startsWith("repository.") },
  { title: "Engine", prefix: engine },
  { title: "Scenarios", prefix: scenarios },
  { title: "Commands", prefix: startsWith("execution.commands.") },
  { title: "Package registries", prefix: startsWith("registries.") },
  { title: "Other", prefix: () => "" },
];

const LABELS: Readonly<Record<string, string>> = {
  "execution.scenario_timeout": "Timeout",
  "execution.post_execution_cleanup.enabled": "Cleanup after a scenario",
  "execution.commands.environment": "Environment variables passed",
  "execution.commands.max_output": "Largest output kept",
};

const WORDS: Readonly<Record<string, string>> = { url: "URL" };

export function labelOf(key: string, prefix: string): string {
  const fixed = LABELS[key];
  if (fixed !== undefined) {
    return fixed;
  }
  const rest = key.startsWith(prefix) ? key.slice(prefix.length) : key;
  const label = rest
    .split(/[._]/)
    .filter((w) => w !== "")
    .map((w) => WORDS[w] ?? w)
    .join(" ");
  return label.charAt(0).toUpperCase() + label.slice(1);
}

export function formatValue(value: EntryValue | undefined): string {
  if (value === undefined) {
    return "—";
  }
  if (typeof value === "boolean") {
    return value ? "ON" : "OFF";
  }
  if (Array.isArray(value)) {
    return value.map(String).join(", ");
  }
  return String(value);
}

// Every entry lands in exactly one section, "Other" catching the keys no section claims.
export function groupEntries(entries: readonly Entry[]): ConfigurationSection[] {
  const rows = new Map<string, ConfigurationRow[]>();
  for (const entry of entries) {
    for (const section of SECTIONS) {
      const prefix = section.prefix(entry.key);
      if (prefix !== undefined) {
        const row = { key: entry.key, label: labelOf(entry.key, prefix), entry };
        rows.set(section.title, [...(rows.get(section.title) ?? []), row]);
        break;
      }
    }
  }
  return SECTIONS.flatMap(({ title }) => {
    const sectionRows = rows.get(title);
    return sectionRows === undefined ? [] : [{ title, rows: sectionRows }];
  });
}

export function selectPlugins(plugins: readonly Plugin[], query: string): Plugin[] {
  const q = query.trim().toLowerCase();
  return plugins.filter((p) =>
    [p.id, p.name, p.description ?? ""].some((f) => f.toLowerCase().includes(q)),
  );
}
