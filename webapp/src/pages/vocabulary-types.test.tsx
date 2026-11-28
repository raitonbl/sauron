import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { decodeVocabulary } from "../api/decoders";
import type { Vocabulary } from "../api/types";
import { VocabularyTypesPage } from "./vocabulary-types";

async function opened(): Promise<Vocabulary> {
  const value = decodeVocabulary(await golden("vocabulary.json"));
  const client = { getVocabulary: async () => value } as unknown as ApiClient;
  render(<VocabularyTypesPage client={client} />);
  await screen.findByText(`${value.spec.types.length} types`);
  return value;
}

afterEach(cleanup);

describe("TestVocabularyTypes", () => {
  test.each<[string]>([["vocabulary.json: types and dynamic values"]])("%s", async () => {
    // Arrange
    // Act
    const value = await opened();
    // Assert
    expect(screen.getByText(`${value.spec.types.length} types`)).toBeDefined();
    const descriptions = [...document.querySelectorAll(".vocabulary-type dd")].map(
      (d) => d.textContent,
    );
    for (const t of value.spec.types) {
      expect(descriptions).toContain(t.description);
    }
    const paths = [...document.querySelectorAll(".vocabulary-type dt code")].map(
      (c) => c.textContent,
    );
    expect(paths).toEqual(value.spec.dynamicValues.map((d) => d.path));
    expect(
      screen.getByRole("link", { name: "Types and values" }).getAttribute("aria-current"),
    ).toBe("page");
  });

  test.each<[string, string]>([
    ["no board example value: integration-tests", "integration-tests"],
    ["no board example value: SUCCEEDED", "SUCCEEDED"],
  ])("%s", async (_, example) => {
    // Arrange
    const value = await opened();
    const inDescriptions = [...value.spec.types, ...value.spec.dynamicValues].some((x) =>
      x.description.includes(example),
    );
    // Act
    const text = document.body.textContent ?? "";
    // Assert
    expect(text.includes(example)).toBe(inDescriptions);
  });
});
