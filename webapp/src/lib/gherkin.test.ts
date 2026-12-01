import { describe, expect, test } from "bun:test";
import { type GherkinToken, gherkinLine } from "./gherkin";

describe("TestGherkinLine", () => {
  test.each<[string, string, GherkinToken[]]>([
    ["empty", "", []],
    [
      "feature keyword",
      "Feature: Deploy",
      [
        { kind: "keyword", text: "Feature:" },
        { kind: "text", text: " Deploy" },
      ],
    ],
    [
      "indented step with a string and a template",
      '    Given a pipeline for "{{ .Parameters.version }}" on {{ .Parameters.env }}',
      [
        { kind: "text", text: "    " },
        { kind: "keyword", text: "Given" },
        { kind: "text", text: " a pipeline for " },
        { kind: "string", text: '"{{ .Parameters.version }}"' },
        { kind: "text", text: " on " },
        { kind: "template", text: "{{ .Parameters.env }}" },
      ],
    ],
    [
      "scenario outline before scenario",
      "  Scenario Outline: x",
      [
        { kind: "text", text: "  " },
        { kind: "keyword", text: "Scenario Outline:" },
        { kind: "text", text: " x" },
      ],
    ],
    [
      "tags",
      "  @release @smoke",
      [
        { kind: "text", text: "  " },
        { kind: "tag", text: "@release" },
        { kind: "text", text: " " },
        { kind: "tag", text: "@smoke" },
      ],
    ],
    ["comment", "# a note", [{ kind: "comment", text: "# a note" }]],
    ["a word starting like a keyword is text", "Andrew", [{ kind: "text", text: "Andrew" }]],
    ["table row", "| name |", [{ kind: "text", text: "| name |" }]],
  ])("%s", (_, line, expected) => {
    // Arrange
    // Act
    const tokens = gherkinLine(line);
    // Assert
    expect(tokens).toEqual(expected);
    expect(tokens.map((t) => t.text).join("")).toBe(line);
  });
});
