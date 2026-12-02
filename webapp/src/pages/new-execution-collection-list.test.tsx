import { afterEach, describe, expect, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { type ApiClient, ApiError } from "../api/client";
import { arr } from "../api/decode";
import { decodeApiErrorBody, decodeCollection, decodeEntry } from "../api/decoders";
import type { Collection, Entry } from "../api/types";
import { NewExecutionCollectionList } from "./new-execution-collection-list";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const collections = arr(decodeCollection)(await golden("collection-list.json"));
const configuration = arr(decodeEntry)(await golden("configuration.json"));
const withoutWorkDirectory = configuration.filter((e) => e.key !== "web.work_directory");

const listed = <T,>(rows: T[]) => ({
  items: rows,
  totalCount: rows.length,
  resultCount: rows.length,
});

// The picker calls only listCollections and, when there is none, listConfiguration.
function fakeClient(items: Collection[], entries: Entry[]): ApiClient {
  return {
    listCollections: async () => listed(items),
    listConfiguration: async () => listed(entries),
  } as unknown as ApiClient;
}

const internal = new ApiError(500, decodeApiErrorBody(await golden("error/INTERNAL.json")));

// listCollections answers each call with the next of answers: a list, an error, or never.
function scriptedClient(...answers: ("never" | Error | Collection[])[]): ApiClient {
  return {
    listCollections: () => {
      const answer = answers.shift() ?? "never";
      return answer === "never"
        ? new Promise(() => {})
        : answer instanceof Error
          ? Promise.reject(answer)
          : Promise.resolve(listed(answer));
    },
    listConfiguration: async () => listed(configuration),
  } as unknown as ApiClient;
}

interface Picked {
  chosen: string[];
}

async function renderPicker(
  items: Collection[],
  entries: Entry[] = configuration,
  client: ApiClient = fakeClient(items, entries),
): Promise<Picked> {
  const picked: Picked = { chosen: [] };
  await act(async () => {
    render(
      <NewExecutionCollectionList
        client={client}
        chosen=""
        disabled={false}
        onChoose={(c) => picked.chosen.push(c)}
      />,
    );
  });
  return picked;
}

const status = (): string => screen.getByRole("status").textContent ?? "";

const radioNames = (): string[] =>
  screen
    .getAllByRole<HTMLInputElement>("radio")
    .map((r) => r.labels?.[0]?.querySelector(".wizard-collection-name")?.textContent ?? "");

afterEach(cleanup);

describe("TestNewExecutionCollectionList", () => {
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

  test.each<[string, string, string]>([
    ["a radio picks the collection; its row says its files", "deploy", "deploy1 file"],
    ["four files: plural", "billing", "billing4 files"],
  ])("%s", async (_, name, row) => {
    // Arrange
    const picked = await renderPicker(collections);
    const radio = screen.getByRole<HTMLInputElement>("radio", { name: new RegExp(`^${name}`) });
    // Act
    fireEvent.click(radio);
    // Assert
    expect(picked.chosen).toEqual([name]);
    expect(radio.labels?.[0]?.textContent).toBe(row);
    expect(screen.getByRole("group", { name: "Collections" })).toBeDefined();
  });

  test.each<[string, ApiClient, RegExp]>([
    ["loading: announced politely", scriptedClient("never"), /^Loading the collections…$/],
    [
      "empty: announced politely",
      scriptedClient([]),
      /^No collection in \/home\/me\/\.sauron\/collections\./,
    ],
    ["load error: announced politely, not as an alert", scriptedClient(internal), /\S/],
    ["collections: nothing to announce", scriptedClient(collections), /^$/],
  ])("%s", async (_, client, expected) => {
    // Arrange
    // Act
    await renderPicker([], configuration, client);
    // Assert
    await waitFor(() => expect(status()).toMatch(expected));
    expect(screen.queryAllByRole("alert")).toHaveLength(0);
  });

  test.each<[string]>([["load error: Try again loads the collections again"]])("%s", async () => {
    // Arrange
    await renderPicker([], configuration, scriptedClient(internal, collections));
    const retry = await screen.findByRole("button", { name: "Try again" });
    // Act
    await act(async () => {
      retry.click();
    });
    // Assert
    await waitFor(() => expect(radioNames()).toEqual(["billing", "deploy", "smoke"]));
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
    expect(status()).toBe("");
  });

  test.each<[string]>([["load error: focus stays in the picker through a retry"]])(
    "%s",
    async () => {
      // Arrange
      let answer: (rows: Collection[]) => void = () => {};
      const pending = new Promise<Collection[]>((resolve) => {
        answer = resolve;
      });
      let calls = 0;
      const client = {
        listCollections: async () =>
          calls++ === 0 ? Promise.reject(internal) : listed(await pending),
        listConfiguration: async () => listed(configuration),
      } as unknown as ApiClient;
      await renderPicker([], configuration, client);
      const retry = await screen.findByRole("button", { name: "Try again" });
      retry.focus();
      // Act
      await act(async () => {
        retry.click();
      });
      const whileLoading = document.activeElement;
      await act(async () => {
        answer(collections);
      });
      // Assert
      expect(whileLoading).toBe(retry);
      expect(retry.getAttribute("aria-disabled")).toBe("true");
      await waitFor(() => expect(document.activeElement?.tagName).toBe("INPUT"));
    },
  );

  test.each<[string, boolean, boolean[]]>([
    ["disabled: every radio is locked", true, [true, true, true]],
    ["enabled: every radio answers", false, [false, false, false]],
  ])("%s", async (_, disabled, expected) => {
    // Arrange
    const client = fakeClient(collections, configuration);
    const picker = (locked: boolean) => (
      <NewExecutionCollectionList client={client} chosen="" disabled={locked} onChoose={() => {}} />
    );
    const { rerender } = render(picker(false));
    await screen.findAllByRole("radio");
    // Act
    rerender(picker(disabled));
    // Assert
    expect(screen.getAllByRole("radio").map((c) => c.matches(":disabled"))).toEqual(expected);
  });

  test.each<[string, string[]]>([
    ["errors: listed under the collections and described by them", ["the path does not exist"]],
  ])("%s", async (_, errors) => {
    // Arrange
    // Act
    render(
      <NewExecutionCollectionList
        client={fakeClient(collections, configuration)}
        chosen=""
        disabled={false}
        errors={errors}
        onChoose={() => {}}
      />,
    );
    // Assert
    const group = await screen.findByRole("group", { name: "Collections" });
    const described = document.getElementById(group.getAttribute("aria-describedby") ?? "");
    expect(described?.textContent).toBe(errors.join(""));
  });

  test.each<[string, string]>([
    ["long name: the whole name is in title", "a-collection-whose-name-runs-past-the-picker-width"],
  ])("%s", async (_, name) => {
    // Arrange
    // Act
    await renderPicker([{ name, numberOfFeatures: 1 }]);
    // Assert
    expect(
      screen
        .getByRole<HTMLInputElement>("radio", { name: new RegExp(`^${name}`) })
        .labels?.[0]?.querySelector(`[title="${name}"]`),
    ).not.toBeNull();
  });
});
