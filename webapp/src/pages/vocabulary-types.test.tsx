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
    const descriptions = [...document.querySelectorAll(".vocabulary-type-description")].map(
      (d) => d.textContent,
    );
    for (const t of value.spec.types) {
      expect(descriptions).toContain(t.description);
    }
    const paths = [...document.querySelectorAll(".vocabulary-dynamic-values dt code")].map(
      (c) => c.textContent,
    );
    expect(paths).toEqual(value.spec.dynamicValues.map((d) => d.path));
    expect(
      screen.getByRole("link", { name: "Types and values" }).getAttribute("aria-current"),
    ).toBe("page");
  });

  test.each<[string]>([["vocabulary.json: each type shows its examples"]])("%s", async () => {
    // Arrange
    // Act
    const value = await opened();
    // Assert
    const shown = [...document.querySelectorAll(".vocabulary-type")].map((li) =>
      [...li.querySelectorAll(".vocabulary-example")].map((c) => c.textContent),
    );
    expect(shown).toEqual(value.spec.types.map((t) => t.examples));
  });
});
