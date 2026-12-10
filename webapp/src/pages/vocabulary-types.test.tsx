import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { apiError, golden, listed } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { arr } from "../api/decode";
import { decodeProjectItem, decodeProjectType, decodeVocabulary } from "../api/decoders";
import type { Vocabulary } from "../api/types";
import { typesCountText } from "../lib/vocabulary";
import { VocabularyTypesPage } from "./vocabulary-types";

// Every project of project-list.json answers project-type-list.json, but those named in unread.
async function opened(unread: readonly string[] = []): Promise<Vocabulary> {
  const value = decodeVocabulary(await golden("vocabulary.json"));
  const projects = arr(decodeProjectItem)(await golden("project-list.json"));
  const types = arr(decodeProjectType)(await golden("project-type-list.json"));
  const failure = await apiError(500, "INTERNAL");
  const client = {
    getVocabulary: async () => value,
    listProjects: async () => listed(projects),
    listProjectTypes: async (name: string) => {
      if (unread.includes(name)) {
        throw failure;
      }
      return listed(types);
    },
  } as unknown as ApiClient;
  render(<VocabularyTypesPage client={client} />);
  await screen.findByRole("heading", { name: "Project types" });
  return value;
}

const projectTypes = (): HTMLElement => screen.getByRole("region", { name: "Project types" });
const typeNames = (within_: HTMLElement): (string | null | undefined)[] =>
  [...within_.querySelectorAll(".vocabulary-type")].map(
    (li) => li.querySelector(".vocabulary-type-name")?.textContent,
  );

afterEach(cleanup);

describe("TestVocabularyTypes", () => {
  test.each<[string]>([["vocabulary.json: types and dynamic values"]])("%s", async () => {
    // Arrange
    // Act
    const value = await opened();
    // Assert
    expect(screen.getByText(typesCountText(value.spec.types, 4))).toBeDefined();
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
    const shown = [...document.querySelectorAll(".vocabulary-types")]
      .slice(0, 1)
      .flatMap((ul) => [...ul.querySelectorAll(".vocabulary-type")])
      .map((li) => [...li.querySelectorAll(".vocabulary-example")].map((c) => c.textContent));
    expect(shown).toEqual(value.spec.types.map((t) => t.examples));
  });
});

describe("TestVocabularyProjectTypes", () => {
  test.each<[string]>([["each project's types, with a link to the project and their values"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await opened();
      // Assert
      const section = projectTypes();
      expect(section.textContent).toContain(
        "Added by a project in its index file. Only that project's scenarios can use them.",
      );
      expect(typeNames(section)).toEqual(["{version}", "{zone}", "{version}", "{zone}"]);
      const [version, zone] = [...section.querySelectorAll<HTMLElement>(".vocabulary-type")];
      expect(version?.textContent).toContain("A release number.");
      expect(version?.querySelector(".vocabulary-example")?.textContent).toBe("0.1.0");
      expect(
        within(version as HTMLElement)
          .getByRole("link", { name: "ci" })
          .getAttribute("href"),
      ).toBe("/project/ci/parameters");
      // No example given: the words its schema lists.
      expect(
        [...(zone?.querySelectorAll(".vocabulary-example") ?? [])].map((c) => c.textContent),
      ).toEqual(["eu", "us"]);
    },
  );

  test.each<[string, string, string, string[]]>([
    ["one project", "features", "", ["{version}", "{zone}"]],
    ["the search narrows them too", "", "zone", ["{zone}", "{zone}"]],
    ["both", "ci", "release", ["{version}"]],
  ])("%s", async (_, project, query, want) => {
    // Arrange
    await opened();
    // Act
    fireEvent.change(screen.getByLabelText("Project"), { target: { value: project } });
    fireEvent.change(screen.getByLabelText("Search"), { target: { value: query } });
    // Assert
    expect(typeNames(projectTypes())).toEqual(want);
    expect(document.querySelector(".vocabulary-count")?.textContent).toContain(
      `${want.length} from ${want.length === 1 ? "a project" : "projects"}`,
    );
  });

  test.each<[string]>([["a project whose index cannot be read is named, the others listed"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await opened(["ci"]);
      // Assert
      const section = projectTypes();
      expect(section.textContent).toContain(
        "The index file of ci could not be read, so its types are not listed.",
      );
      expect(typeNames(section)).toEqual(["{version}", "{zone}"]);
      expect(
        [...screen.getByLabelText<HTMLSelectElement>("Project").options].map((o) => o.text),
      ).toEqual(["All projects", "features"]);
    },
  );
});
