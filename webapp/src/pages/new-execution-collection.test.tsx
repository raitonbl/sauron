import { afterEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { type JSX, useReducer } from "react";
import type { ApiClient } from "../api/client";
import { arr } from "../api/decode";
import { decodeCollection } from "../api/decoders";
import { initialWizard, wizardReducer } from "../state/wizard";
import { NewExecutionCollection } from "./new-execution-collection";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const collections = arr(decodeCollection)(await golden("collection-list.json"));

// The step calls only listCollections.
const client = {
  listCollections: async () => ({
    items: collections,
    totalCount: collections.length,
    resultCount: collections.length,
  }),
} as unknown as ApiClient;

function Step(): JSX.Element {
  const [state, dispatch] = useReducer(wizardReducer, undefined, initialWizard);
  return <NewExecutionCollection client={client} state={state} dispatch={dispatch} />;
}

async function renderStep(): Promise<void> {
  await act(async () => {
    render(<Step />);
  });
}

const tagInput = (): HTMLInputElement => screen.getByRole("textbox", { name: "Tags" });

const chips = (): string[] =>
  [...document.querySelectorAll(".tag-chip")].map((c) => c.textContent ?? "");

function addTag(text: string, key = "Enter"): void {
  fireEvent.change(tagInput(), { target: { value: text } });
  fireEvent.keyDown(tagInput(), { key });
}

function hintOf(input: HTMLElement): string {
  return (input.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent ?? "")
    .join(" | ");
}

afterEach(cleanup);

describe("TestNewExecutionCollectionStep", () => {
  test.each<[string, string, RegExp]>([
    ["Name: a labelled input with its hint", "Name", /^Filled in from the collection\./],
    ["Tags: a labelled input with its count", "Tags", /^0 of 5 tags used$/],
    ["Description: a labelled textarea with its counter", "Description (optional)", /^0 of 280/],
  ])("%s", async (_, label, hint) => {
    // Arrange
    // Act
    await renderStep();
    // Assert
    expect(hintOf(screen.getByRole("textbox", { name: label }))).toMatch(hint);
  });

  test.each<[string, string]>([["choosing a collection fills the name", "deploy"]])(
    "%s",
    async (_, collection) => {
      // Arrange
      await renderStep();
      // Act
      fireEvent.click(screen.getByRole("radio", { name: new RegExp(`^${collection}`) }));
      // Assert
      expect(screen.getByRole<HTMLInputElement>("textbox", { name: "Name" }).value).toBe(
        collection,
      );
    },
  );

  test.each<[string, () => void, string[], string]>([
    ["Enter adds a lowered tag", () => addTag("Release"), ["release"], "1 of 5 tags used"],
    ["a comma adds a tag", () => addTag("cli", ","), ["cli"], "1 of 5 tags used"],
    [
      "leaving the input adds the typed tag",
      () => {
        fireEvent.change(tagInput(), { target: { value: "Cli" } });
        fireEvent.blur(tagInput());
      },
      ["cli"],
      "1 of 5 tags used",
    ],
    [
      "Backspace in the empty input removes the last tag",
      () => {
        addTag("a");
        addTag("b");
        fireEvent.keyDown(tagInput(), { key: "Backspace" });
      },
      ["a"],
      "1 of 5 tags used",
    ],
    [
      "Backspace with text typed removes nothing",
      () => {
        addTag("a");
        fireEvent.change(tagInput(), { target: { value: "b" } });
        fireEvent.keyDown(tagInput(), { key: "Backspace" });
      },
      ["a"],
      "1 of 5 tags used",
    ],
  ])("%s", async (_, act, expected, count) => {
    // Arrange
    await renderStep();
    // Act
    act();
    // Assert
    expect(chips()).toEqual(expected);
    expect(hintOf(tagInput())).toBe(count);
  });

  test.each<[string, string]>([["the remove button removes its tag and focus returns", "release"]])(
    "%s",
    async (_, tag) => {
      // Arrange
      await renderStep();
      addTag(tag);
      const remove = screen.getByRole("button", { name: `Remove the tag ${tag}` });
      remove.focus();
      // Act
      fireEvent.click(remove);
      // Assert
      expect(chips()).toEqual([]);
      expect(document.activeElement).toBe(tagInput());
    },
  );

  test.each<[string, string, string]>([
    ["a tag with a space: refused at the field", "no space", "A tag is 1 to 32 of a-z, 0-9 and -"],
  ])("%s", async (_, text, error) => {
    // Arrange
    await renderStep();
    // Act
    addTag(text);
    // Assert
    expect(chips()).toEqual([]);
    expect(tagInput().getAttribute("aria-invalid")).toBe("true");
    expect(hintOf(tagInput())).toBe(`0 of 5 tags used | ${error}`);
    expect(screen.getByRole("alert").textContent).toBe(error);
  });

  test.each<[string, string, string]>([
    ["the counter follows the description", "Checks the release", "18 of 280 characters"],
  ])("%s", async (_, text, counter) => {
    // Arrange
    await renderStep();
    const description = screen.getByRole("textbox", { name: "Description (optional)" });
    // Act
    fireEvent.change(description, { target: { value: text } });
    // Assert
    expect(hintOf(description)).toBe(counter);
  });
});
