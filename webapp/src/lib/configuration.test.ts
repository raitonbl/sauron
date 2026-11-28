import { describe, expect, test } from "bun:test";
import { golden } from "../../tests/live";
import { arr } from "../api/decode";
import { decodeEntry, decodePlugin } from "../api/decoders";
import type { Entry, EntryValue } from "../api/types";
import { formatValue, groupEntries, labelOf, selectPlugins } from "./configuration";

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
    expect(sections.flatMap((s) => s.rows)).toHaveLength(entries.length);
  });

  test.each<[string, string, string, string]>([
    ["engine of the selected engine", "engines.gitlab-ci.url", "Engine", "URL"],
    ["engine without a name", "engine.namespace", "Engine", "Namespace"],
    ["scenarios", "execution.scenario_timeout", "Scenarios", "Timeout"],
    ["commands", "execution.commands.max_output", "Commands", "Largest output kept"],
    ["registries", "registries.npm.url", "Package registries", "Npm URL"],
  ])("%s", (_, key, title, label) => {
    // Arrange
    const entries: Entry[] = [{ key, value: "v" }];
    // Act
    const sections = groupEntries(entries);
    // Assert
    expect(sections.map((s) => s.title)).toEqual([title]);
    expect(sections[0]?.rows[0]?.label).toBe(label);
  });

  test.each<[string]>([["rows keep the API's order"]])("%s", () => {
    // Arrange
    const entries: Entry[] = [
      { key: "repository.url", value: "u" },
      { key: "repository.kind", value: "k" },
    ];
    // Act
    const rows = groupEntries(entries)[0]?.rows ?? [];
    // Assert
    expect(rows.map((r) => r.key)).toEqual(["repository.url", "repository.kind"]);
  });
});

describe("TestLabelOf", () => {
  test.each<[string, string, string]>([
    ["execution.scenario_timeout", "execution.", "Timeout"],
    ["execution.post_execution_cleanup.enabled", "execution.", "Cleanup after a scenario"],
    ["execution.commands.environment", "execution.commands.", "Environment variables passed"],
    ["execution.commands.max_output", "execution.commands.", "Largest output kept"],
    ["engines.gitlab-ci.ref_parameter", "engines.gitlab-ci.", "Ref parameter"],
    ["post_execution_cleanup.enabled", "", "Post execution cleanup enabled"],
    ["repository.url", "repository.", "URL"],
  ])("%s without %s → %s", (key, prefix, want) => {
    // Arrange
    // Act
    const label = labelOf(key, prefix);
    // Assert
    expect(label).toBe(want);
  });
});

describe("TestFormatValue", () => {
  test.each<[string, EntryValue | undefined, string]>([
    ["true", true, "ON"],
    ["false", false, "OFF"],
    ["a list", ["PATH", "HOME"], "PATH, HOME"],
    ["a number", 20, "20"],
    ["a string", "5m", "5m"],
    ["no value", undefined, "—"],
  ])("%s", (_, value, want) => {
    // Arrange
    // Act
    const text = formatValue(value);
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
