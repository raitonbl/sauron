import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { arr } from "../api/decode";
import { decodeEntry, decodeInfo, decodePlugin } from "../api/decoders";
import type { Entry, EntryValue } from "../api/types";
import {
  formatValue,
  groupEntries,
  groupRegistries,
  readableLabel,
  selectPlugins,
  withInfo,
} from "./configuration";

const plainValue = (entry: Entry): EntryValue | undefined =>
  "value" in entry ? entry.value : undefined;

const configuration = async (): Promise<Entry[]> =>
  arr(decodeEntry)(await golden("configuration.json"));

describe("TestGroupEntries", () => {
  test.each<[string]>([["configuration.json: sections in order"]])("%s", async () => {
    // Arrange
    const entries = await configuration();
    // Act
    const sections = groupEntries(entries);
    // Assert
    expect(sections.map((s) => s.title)).toEqual([
      "Repository",
      "Engine",
      "Scenarios",
      "Commands",
      "Package registries",
      "Storage",
    ]);
  });

  test.each<[string]>([["configuration.json: repository.token is a sensitive Repository row"]])(
    "%s",
    async () => {
      // Arrange
      const entries = await configuration();
      // Act
      const repository = groupEntries(entries).find((s) => s.title === "Repository");
      // Assert
      const token = repository?.rows.find((r) => r.key === "repository.token");
      expect(token?.entry.sensitive).toBe(true);
      expect(token?.label).toBe("Token");
    },
  );

  test.each<[string]>([["an unknown key lands in Other and no entry is lost"]])("%s", async () => {
    // Arrange
    const entries = [...(await configuration()), { key: "something.new", value: "x" }];
    // Act
    const sections = groupEntries(entries);
    // Assert
    const other = sections.find((s) => s.title === "Other");
    expect(other?.rows.map((r) => r.key)).toEqual(["something.new"]);
    // Every entry has a row, but the age executions are kept for: it is in the note of their count.
    const rows = sections.flatMap((s) => s.rows);
    expect(rows).toHaveLength(entries.length - 1);
    expect(rows.find((r) => r.key === "web.execution_cache.number_of_records")?.note).toContain(
      "none older than 3 days",
    );
  });

  test.each<[string, string, string, string]>([
    ["engine of the selected engine", "engines.gitlab-ci.url", "Engine", "URL"],
    ["engine without a name", "engine.namespace", "Engine", "Namespace"],
    ["scenarios", "execution.scenario_timeout", "Scenarios", "Timeout"],
    ["commands", "execution.commands.max_output", "Commands", "Largest output kept"],
    ["engine ref parameter", "engines.gitlab-ci.refParameter", "Engine", "Ref parameter"],
    ["engine taken from the repository", "engines.gitlab-ci.$ref", "Engine", "Same as"],
    ["registries", "registries.npm.server", "Package registries", "Npm server"],
    ["web app", "web.work_directory", "Web app", "Work directory"],
  ])("%s", (_, key, title, label) => {
    // Arrange
    const entries: Entry[] = [{ key, value: "v" }];
    // Act
    const sections = groupEntries(entries);
    // Assert
    expect(sections.map((s) => s.title)).toEqual([title]);
    expect(sections[0]?.rows[0]?.label).toBe(label);
  });

  test.each<[string, Entry[], string[]]>([
    [
      "known fields follow the design's order",
      [
        { key: "repository.token", sensitive: true },
        { key: "repository.url", value: "u" },
        { key: "repository.kind", value: "k" },
      ],
      ["repository.kind", "repository.url", "repository.token"],
    ],
    [
      "unknown fields follow, in the API's order",
      [
        { key: "repository.zeta", value: "z" },
        { key: "repository.alpha", value: "a" },
        { key: "repository.url", value: "u" },
      ],
      ["repository.url", "repository.zeta", "repository.alpha"],
    ],
  ])("%s", (_, entries, want) => {
    // Arrange
    // Act
    const rows = groupEntries(entries)[0]?.rows ?? [];
    // Assert
    expect(rows.map((r) => r.key)).toEqual(want);
  });
});

describe("TestWithInfo", () => {
  test.each<[string, Entry[], string[]]>([
    [
      "adds the home, the kinds and the engine's name",
      [],
      ["storage.home", "repository.kind", "engines.gitlab-ci.name", "engines.gitlab-ci.kind"],
    ],
    [
      "keeps the configuration's own kind",
      [{ key: "repository.kind", value: "github" }],
      ["repository.kind", "storage.home", "engines.gitlab-ci.name", "engines.gitlab-ci.kind"],
    ],
  ])("%s", async (_, entries, want) => {
    // Arrange
    const info = decodeInfo(await golden("info.json"));
    // Act
    const all = withInfo(entries, info);
    // Assert
    expect(all.map((e) => e.key)).toEqual(want);
    expect(all.find((e) => e.key === "repository.kind")).toEqual(
      entries[0] ?? { key: "repository.kind", value: "gitlab" },
    );
  });
});

describe("TestStorage", () => {
  test.each<[string]>([["the home and the retention are one section, the retention one row"]])(
    "%s",
    async () => {
      // Arrange
      const info = decodeInfo(await golden("info.json"));
      const entries = withInfo(await configuration(), info);

      // Act
      const storage = groupEntries(entries).find((s) => s.title === "Storage");

      // Assert
      expect(
        storage?.rows.map((r) => [r.label, formatValue(plainValue(r.entry), r.key), r.note]),
      ).toEqual([
        ["Home directory", "/home/dev/.sauron", undefined],
        [
          "Executions kept",
          "10",
          "For each project, and none older than 3 days after it finished. The oldest is removed first.",
        ],
      ]);
    },
  );
});

describe("TestGroupRegistries", () => {
  test.each<[string]>([["grouped by registry, fields in the design's order and labels"]])(
    "%s",
    () => {
      // Arrange
      const entries: Entry[] = [
        { key: "registries.container.pull_wait", value: "30s" },
        { key: "registries.container.provider", value: "docker" },
        { key: "registries.container.platform", value: "linux/amd64" },
        { key: "registries.npm.client", value: "npm" },
        { key: "registries.npm.server", value: "s" },
        { key: "registries.other.max_attempts", value: 3 },
      ];
      const rows = groupEntries(entries)[0]?.rows ?? [];
      // Act
      const registries = groupRegistries(rows);
      // Assert
      expect(registries.map((r) => [r.title, r.rows.map((row) => row.label)])).toEqual([
        ["npm", ["Server", "Client"]],
        ["Container", ["Provider", "Platform", "Pull wait"]],
        ["Other", ["Max attempts"]],
      ]);
    },
  );

  test.each<[string, string[], string[]]>([
    ["known ones in a fixed order", ["container", "npm", "maven"], ["Maven", "npm", "Container"]],
    [
      "unknown ones after, by name",
      ["zeta", "container", "alpha", "maven"],
      ["Maven", "Container", "Alpha", "Zeta"],
    ],
  ])("%s", (_, names, want) => {
    // Arrange
    const entries: Entry[] = names.map((n) => ({ key: `registries.${n}.server`, value: "s" }));
    const rows = groupEntries(entries)[0]?.rows ?? [];
    // Act
    const registries = groupRegistries(rows);
    // Assert
    expect(registries.map((r) => r.title)).toEqual(want);
  });
});

describe("TestReadableLabel", () => {
  test.each<[string, string]>([
    ["ref_parameter", "Ref parameter"],
    ["refParameter", "Ref parameter"],
    ["post_execution_cleanup.enabled", "Post execution cleanup enabled"],
    ["url", "URL"],
  ])("%s → %s", (key, want) => {
    // Arrange
    // Act
    const label = readableLabel(key);
    // Assert
    expect(label).toBe(want);
  });
});

describe("TestFormatValue", () => {
  test.each<[string, EntryValue | undefined, string, string]>([
    ["a number", 20, "", "20"],
    ["a string", "5m", "", "5m"],
    ["no value", undefined, "", "—"],
    ["bytes, whole", 1048576, "execution.commands.max_output", "1 MiB"],
    ["bytes, KiB", 65536, "execution.commands.max_output", "64 KiB"],
    ["bytes, fraction", 1536, "execution.commands.max_output", "1.5 KiB"],
    ["bytes, small", 500, "execution.commands.max_output", "500 B"],
  ])("%s", (_, value, key, want) => {
    // Arrange
    // Act
    const text = formatValue(value, key);
    // Assert
    expect(text).toBe(want);
  });
});

describe("TestSelectPlugins", () => {
  test.each<[string, string, string[]]>([
    ["empty query keeps all", "", ["helm", "maven", "npm", "slack"]],
    ["matches the id", "slack", ["slack"]],
    ["matches the name", "NOTIFY", ["slack"]],
    ["matches the description", "artefacts", ["maven"]],
    ["matches the kind", "notification", ["slack"]],
    ["no match", "nothing", []],
  ])("%s", async (_, query, want) => {
    // Arrange
    const plugins = arr(decodePlugin)(await golden("plugin.json"));
    // Act
    const shown = selectPlugins(plugins, query);
    // Assert
    expect(shown.map((p) => p.id)).toEqual(want);
  });
});
