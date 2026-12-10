import { afterEach, describe, expect, mock, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { golden } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { decodeVocabulary } from "../api/decoders";
import type { Vocabulary } from "../api/types";
import { VocabularyPage } from "./vocabulary";

const vocabulary = async (): Promise<Vocabulary> =>
  decodeVocabulary(await golden("vocabulary.json"));

async function opened(
  getVocabularyText: ApiClient["getVocabularyText"] = async () => "",
): Promise<Vocabulary> {
  const value = await vocabulary();
  const client = {
    getVocabulary: async () => value,
    getVocabularyText,
  } as unknown as ApiClient;
  render(<VocabularyPage client={client} />);
  await screen.findByText(`${value.spec.sentences.length} sentences`);
  return value;
}

const originalClipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");
const { createObjectURL, revokeObjectURL } = URL;
// happy-dom follows a clicked link, which would leave the test's document on the blob URL.
const anchorClick = HTMLAnchorElement.prototype.click;

afterEach(() => {
  cleanup();
  if (originalClipboard !== undefined) {
    Object.defineProperty(navigator, "clipboard", originalClipboard);
  }
  URL.createObjectURL = createObjectURL;
  URL.revokeObjectURL = revokeObjectURL;
  HTMLAnchorElement.prototype.click = anchorClick;
});

describe("TestVocabulary", () => {
  test.each<[string]>([["vocabulary.json: the count is the document's"]])("%s", async () => {
    // Arrange
    const value = await vocabulary();
    // Act
    await opened();
    // Assert
    expect(screen.getByText(`${value.spec.sentences.length} sentences`)).toBeDefined();
    expect(document.querySelectorAll(".sentence")).toHaveLength(value.spec.sentences.length);
    expect(screen.getByText(value.metadata.cli.version)).toBeDefined();
    expect(screen.getByText(`repository: ${value.metadata.repository}`)).toBeDefined();
    expect(screen.getByRole("link", { name: "Sentences" }).getAttribute("aria-current")).toBe(
      "page",
    );
  });

  test.each<[string]>([["opening a sentence's details"]])("%s", async () => {
    // Arrange
    const value = await opened();
    const sentence = value.spec.sentences.find((s) => s.text.startsWith('job "{string}" status'));
    if (sentence === undefined) {
      throw new Error("fixture lacks the job status sentence");
    }
    const row = [...document.querySelectorAll<HTMLElement>(".sentence")].find(
      (r) => r.querySelector(".sentence-text")?.textContent === sentence.text,
    );
    if (row === undefined) {
      throw new Error("no row for the sentence");
    }
    const toggle = within(row).getByRole("button", { name: "Show details" });
    // Act
    act(() => {
      fireEvent.click(toggle);
    });
    // Assert
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(toggle.getAttribute("aria-label")).toBe("Hide details");
    expect(within(row).getByText(sentence.description)).toBeDefined();
    expect(row.querySelector(".sentence-example")?.textContent).toBe(
      `${sentence.keyword} ${sentence.example}`,
    );
    const lines = [...row.querySelectorAll(".sentence-parameters dd")].map((d) => d.textContent);
    expect(lines).toEqual(
      sentence.parameters.map(
        (p) =>
          `${value.spec.types.find((t) => t.name === p.type)?.description} See Types and values.`,
      ),
    );
    expect(
      within(row)
        .getAllByRole("link")
        .map((a) => a.textContent),
    ).toEqual(sentence.parameters.map(() => "Types and values"));
    expect(screen.queryByText("The name of the job.")).toBeNull();
  });

  test.each<[string]>([["Copy writes keyword and text"]])("%s", async () => {
    // Arrange
    const writeText = mock(async (_: string) => {});
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const value = await opened();
    const first = value.spec.sentences[0];
    // Act
    act(() => {
      fireEvent.click(
        screen.getAllByRole("button", { name: "Copy this sentence" })[0] as HTMLElement,
      );
    });
    // Assert
    expect(writeText).toHaveBeenCalledWith(`${first?.keyword} ${first?.text}`);
  });

  test.each<[string, "json" | "yaml"]>([
    ["YAML downloads the YAML text", "yaml"],
    ["JSON downloads the JSON text", "json"],
  ])("%s", async (_, format) => {
    // Arrange
    const getVocabularyText = mock(async (_: "json" | "yaml") => "apiVersion: v1\n");
    const created = mock((_: Blob) => "blob:http://localhost/vocabulary");
    const revoked = mock((_: string) => {});
    URL.createObjectURL = created;
    URL.revokeObjectURL = revoked;
    const clicked: { href: string; download: string }[] = [];
    HTMLAnchorElement.prototype.click = function (this: HTMLAnchorElement): void {
      clicked.push({ href: this.href, download: this.download });
    };
    await opened(getVocabularyText);
    // Act
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: format.toUpperCase() }));
    });
    // Assert
    expect(getVocabularyText).toHaveBeenCalledWith(format);
    expect(created).toHaveBeenCalledTimes(1);
    expect(revoked).toHaveBeenCalledWith("blob:http://localhost/vocabulary");
    expect(clicked).toEqual([
      { href: "blob:http://localhost/vocabulary", download: `vocabulary.${format}` },
    ]);
    expect(document.querySelector("a[download]")).toBeNull();
  });

  test.each<[string]>([["a search that matches nothing says so in the list's place"]])(
    "%s",
    async () => {
      // Arrange
      await opened();
      // Act
      fireEvent.change(screen.getByLabelText("Search"), { target: { value: "no such sentence" } });
      // Assert
      expect(screen.getByText("0 sentences")).toBeDefined();
      expect(screen.getByText("No sentence matches")).toBeDefined();
      expect(document.querySelector(".sentence-list")).toBeNull();
    },
  );

  test.each<[string, string]>([
    ["source auditor keeps only auditor's", "auditor"],
    ["source core keeps only core's", "core"],
  ])("%s", async (_, source) => {
    // Arrange
    const value = await opened();
    const want = value.spec.sentences.filter((s) => s.source === source).length;
    // Act
    act(() => {
      fireEvent.change(screen.getByLabelText("Source"), { target: { value: source } });
    });
    // Assert
    expect(screen.getByText(`${want} ${want === 1 ? "sentence" : "sentences"}`)).toBeDefined();
    expect(document.querySelectorAll(".sentence")).toHaveLength(want);
  });
});
