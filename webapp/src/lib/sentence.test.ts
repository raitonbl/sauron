import { describe, expect, test } from "bun:test";
import { type SentencePart, splitSentence } from "./sentence";

const text = (value: string): SentencePart => ({ kind: "text", value });
const placeholder = (name: string): SentencePart => ({ kind: "placeholder", name });

describe("TestSplitSentence", () => {
  test.each<[string, string, SentencePart[]]>([
    [
      "quoted placeholder",
      'the branch "{branch}"',
      [text('the branch "'), placeholder("branch"), text('"')],
    ],
    ["no placeholder", "a commit is pushed", [text("a commit is pushed")]],
    ["two adjacent placeholders", "{a}{b}", [placeholder("a"), placeholder("b")]],
    ["unclosed placeholder stays text", "the value {x", [text("the value {x")]],
    [
      "placeholder with a colon and commas",
      "start {enum:AUTO,MANUAL}",
      [text("start "), placeholder("enum:AUTO,MANUAL")],
    ],
    ["empty", "", []],
  ])("%s", (_, given, want) => {
    // Arrange
    const sentence = given;
    // Act
    const got = splitSentence(sentence);
    // Assert
    expect(got).toEqual(want);
  });
});
