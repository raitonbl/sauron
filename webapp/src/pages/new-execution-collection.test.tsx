import { afterEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ApiClient } from "../api/client";
import { arr } from "../api/decode";
import { decodeCollection, decodeEntry } from "../api/decoders";
import type { Collection, Entry } from "../api/types";
import { NewExecutionCollection } from "./new-execution-collection";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const collections = arr(decodeCollection)(await golden("collection-list.json"));
const configuration = arr(decodeEntry)(await golden("configuration.json"));
const withoutWorkDirectory = configuration.filter((e) => e.key !== "web.work_directory");

// The picker calls only listCollections and, when there is none, listConfiguration.
function fakeClient(items: Collection[], entries: Entry[]): ApiClient {
  const listed = <T,>(rows: T[]) => ({
    items: rows,
    totalCount: rows.length,
    resultCount: rows.length,
  });
  return {
    listCollections: async () => listed(items),
    listConfiguration: async () => listed(entries),
  } as unknown as ApiClient;
}

interface Picked {
  chosen: string[];
}

async function renderPicker(
  items: Collection[],
  entries: Entry[] = configuration,
): Promise<Picked> {
  const picked: Picked = { chosen: [] };
  render(
    <NewExecutionCollection
      client={fakeClient(items, entries)}
      collection=""
      onChoose={(c) => picked.chosen.push(c)}
    />,
  );
  await act(async () => {
    screen.getByRole("button", { name: "Choose" }).click();
  });
  return picked;
}

const radioNames = (): string[] =>
  screen.getAllByRole<HTMLInputElement>("radio").map((r) => r.labels?.[0]?.textContent ?? "");

afterEach(cleanup);

describe("TestNewExecutionCollection", () => {
  test.each<[string, Collection[], Entry[], RegExp]>([
    [
      "empty work directory: names it and says where collections go",
      [],
      configuration,
      /No collection in \/home\/me\/\.sauron\/collections\. Put each collection in its own folder there\./,
    ],
    [
      "empty, the work directory not in the configuration: says the work directory",
      [],
      withoutWorkDirectory,
      /No collection in the work directory\. Put each collection in its own folder there\./,
    ],
  ])("%s", async (_, items, entries, expected) => {
    // Arrange
    // Act
    await renderPicker(items, entries);
    // Assert
    expect(document.body.textContent).toMatch(expected);
    expect(screen.queryAllByRole("radio")).toHaveLength(0);
  });

  test.each<[string, string, string[]]>([
    ["no filter: every collection, as one radio group", "", ["billing", "deploy", "smoke"]],
    ["filter narrows by name, any case", "DEP", ["deploy"]],
    ["filter matching nothing: no radio", "zzz", []],
  ])("%s", async (_, query, expected) => {
    // Arrange
    await renderPicker(collections);
    // Act
    fireEvent.change(screen.getByRole("searchbox", { name: "Filter collections" }), {
      target: { value: query },
    });
    // Assert
    expect(screen.queryAllByRole("radio").length > 0 ? radioNames() : []).toEqual(expected);
    expect(new Set(screen.queryAllByRole<HTMLInputElement>("radio").map((r) => r.name)).size).toBe(
      Math.min(expected.length, 1),
    );
  });

  test.each<[string]>([["keyboard: Choose is a disclosure button, a radio picks the collection"]])(
    "%s",
    async () => {
      // Arrange
      const picked = await renderPicker(collections);
      const choose = screen.getByRole("button", { name: "Choose" });
      // Act
      fireEvent.click(screen.getByRole("radio", { name: "deploy" }));
      // Assert
      expect(picked.chosen).toEqual(["deploy"]);
      expect(choose.getAttribute("aria-expanded")).toBe("true");
      expect(document.getElementById(choose.getAttribute("aria-controls") ?? "")).not.toBeNull();
      expect(radioNames()).toEqual(["billing", "deploy", "smoke"]);
      await act(async () => {
        choose.click();
      });
      expect(choose.getAttribute("aria-expanded")).toBe("false");
      expect(screen.queryAllByRole("radio")).toHaveLength(0);
    },
  );
});
