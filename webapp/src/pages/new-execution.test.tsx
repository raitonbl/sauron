import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { type ApiClient, ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeCollection,
  decodeCollectionParameter,
  decodeExecution,
  decodeInfo,
  decodeValidation,
} from "../api/decoders";
import type { CollectionParameter, Execution, ExecutionCreate, Info } from "../api/types";
import { NewExecutionPage } from "./new-execution";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));
const executions = arr(decodeExecution)(await golden("execution-list.json"));
const created = decodeExecution(await golden("execution.json"));
const invalidRequest = decodeApiErrorBody(await golden("error/INVALID_REQUEST.json"));
const listed = <T,>(items: T[]) => ({ items, totalCount: items.length, resultCount: items.length });

// smoke is missing on validation, deploy is invalid, billing is valid; the name "taken" is refused.
function fakeClient(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    listExecutions: async () => listed(executions),
    listCollections: async () =>
      listed(arr(decodeCollection)(await golden("collection-list.json"))),
    validate: async (collection: string) => {
      if (collection === "smoke") {
        throw new ApiError(404, decodeApiErrorBody(await golden("error/PATH_NOT_FOUND.json")));
      }
      return decodeValidation(
        await golden(collection === "deploy" ? "validation-invalid.json" : "validation-ok.json"),
      );
    },
    listCollectionParameters: async () =>
      listed(arr(decodeCollectionParameter)(await golden("collection-parameter-list.json"))),
    readCollectionFile: async () => Bun.file(join(GOLDEN, "collection-file.txt")).text(),
    createExecution: async (body: ExecutionCreate) => {
      if (body.name === "taken") {
        throw new ApiError(400, decodeApiErrorBody(await golden("error/INVALID_REQUEST.json")));
      }
      return created;
    },
    ...overrides,
  } as unknown as ApiClient;
}

// Content inside a modal <dialog> is hidden to role queries in happy-dom.
const hidden = { hidden: true } as const;

const button = (name: string): HTMLButtonElement => screen.getByRole("button", { name, ...hidden });
const textbox = (name: string): HTMLInputElement =>
  screen.getByRole("textbox", { name, ...hidden });
const combobox = (name: string): HTMLSelectElement =>
  screen.getByRole("combobox", { name, ...hidden });

function currentStep(): string {
  return document.querySelector('.wizard-steps [aria-current="step"]')?.textContent ?? "";
}

// Waits out the calls each click starts, which read fixture files and outlast one act.
async function click(name: string): Promise<void> {
  await act(async () => {
    button(name).click();
  });
  await waitFor(() =>
    expect(document.querySelector(".wizard")?.getAttribute("aria-busy")).toBe("false"),
  );
}

async function renderPage(client: ApiClient = fakeClient()): Promise<void> {
  await act(async () => {
    render(<NewExecutionPage client={client} info={info} />);
  });
}

async function chooseCollection(name: string): Promise<void> {
  fireEvent.click(await screen.findByRole("radio", { name: new RegExp(`^${name}`) }));
}

async function toParameters(collection = "billing"): Promise<void> {
  await chooseCollection(collection);
  await click("Next");
  await click("Next");
}

const leaveDialogOpen = (): boolean => document.querySelector("dialog")?.open === true;

beforeEach(() => {
  window.history.replaceState(null, "", "/new");
});

afterEach(cleanup);

describe("TestNewExecutionPage", () => {
  test.each<[string, Execution[], string]>([
    ["the name follows the collection", executions, "billing"],
    [
      "a name a listed execution has gets a suffix",
      executions.map((e, i) => (i === 0 ? { ...e, name: "billing" } : e)),
      "billing 2",
    ],
  ])("%s", async (_, items, name) => {
    // Arrange
    await renderPage(fakeClient({ listExecutions: async () => listed(items) }));
    // Act
    await chooseCollection("billing");
    // Assert
    expect(textbox("Name").value).toBe(name);
    expect(currentStep()).toBe("1Collection");
  });

  test.each<[string]>([["PATH_NOT_FOUND: the reason under the collections, still on Collection"]])(
    "%s",
    async () => {
      // Arrange
      await renderPage();
      await chooseCollection("smoke");
      // Act
      await click("Next");
      // Assert
      expect(currentStep()).toBe("1Collection (has problems)");
      expect(document.activeElement).toBe(
        screen.getByRole("radio", { name: /^billing/ }) as HTMLElement,
      );
      expect(document.querySelector(".wizard-collections .field-errors")?.textContent).toBe(
        "the path does not exist",
      );
    },
  );

  test.each<[string]>([["INVALID: Next waits for the fix; Check again re-validates in place"]])(
    "%s",
    async () => {
      // Arrange
      const answers = ["validation-invalid.json", "validation-invalid.json", "validation-ok.json"];
      const validate = jest.fn(async () => decodeValidation(await golden(answers.shift() ?? "")));
      await renderPage(fakeClient({ validate }));
      await chooseCollection("deploy");
      await click("Next");
      const blocked = button("Next").disabled;
      const reason = document.getElementById(button("Next").getAttribute("aria-describedby") ?? "");
      // Act
      await click("Check again");
      await click("Check again");
      // Assert
      expect(blocked).toBe(true);
      expect(reason?.textContent).toBe("Fix the problems to continue");
      expect(validate).toHaveBeenCalledTimes(3);
      expect(currentStep()).toBe("2Files");
      expect(button("Next").disabled).toBe(false);
      expect(screen.getAllByRole("status")[0]?.textContent).toContain("OK");
    },
  );

  test.each<[string]>([["Parameters: each needs a value, or its default, before Confirm"]])(
    "%s",
    async () => {
      // Arrange
      await renderPage();
      await toParameters();
      // Act
      await click("Next");
      // Assert
      expect(currentStep()).toBe("3Parameters (has problems)");
      expect(combobox("environment").value).toBe("dev");
      expect(combobox("environment").getAttribute("aria-invalid")).toBeNull();
      expect(document.activeElement).toBe(textbox("replicas"));
      expect(textbox("replicas").getAttribute("aria-invalid")).toBe("true");
    },
  );

  test.each<[string, string, string]>([
    ["a value below the minimum", "0", "less than 1"],
    ["a value above the maximum", "6", "greater than 5"],
  ])("Parameters: %s shows the server's words on blur", async (_, value, want) => {
    // Arrange
    await renderPage();
    await toParameters();
    fireEvent.change(textbox("replicas"), { target: { value } });
    // Act
    fireEvent.blur(textbox("replicas"));
    // Assert
    expect(textbox("replicas").getAttribute("aria-invalid")).toBe("true");
    expect(textbox("replicas").closest(".field")?.querySelector(".field-errors")?.textContent).toBe(
      want,
    );
  });

  test.each<[string]>([["the whole way: summary, Start, then the live page"]])("%s", async () => {
    // Arrange
    const createExecution = jest.fn(async (_body: ExecutionCreate) => created);
    await renderPage(fakeClient({ createExecution }));
    await chooseCollection("billing");
    fireEvent.change(textbox("Tags"), { target: { value: "Release" } });
    fireEvent.keyDown(textbox("Tags"), { key: "Enter" });
    fireEvent.change(textbox("Description (optional)"), { target: { value: "Before the tag" } });
    await click("Next");
    await click("Next");
    fireEvent.change(textbox("replicas"), { target: { value: "3" } });
    fireEvent.change(combobox("environment"), { target: { value: "staging" } });
    await click("Next");
    const summary = [...document.querySelectorAll(".wizard-facts > div")].map((d) => d.textContent);
    // Act
    await act(async () => {
      button("Start").click();
    });
    // Assert
    await waitFor(() => expect(window.location.pathname).toBe(`/execution/${created.id}`));
    expect(summary).toEqual([
      "Namebilling",
      "DescriptionBefore the tag",
      "Tagsrelease",
      "Collectionbilling",
      "Files5 files, 27 scenarios OK",
      "Parametersenvironment = stagingreplicas = 3",
      "Maximum concurrency1 of 10 allowed",
    ]);
    expect(createExecution).toHaveBeenCalledWith({
      name: "billing",
      collection: "billing",
      parameters: { environment: "staging", replicas: "3" },
      tags: ["release"],
      description: "Before the tag",
      maximumConcurrency: 1,
    });
    expect(leaveDialogOpen()).toBe(false);
  });

  test.each<[string]>([["refused: each field on its step, the earliest shown"]])("%s", async () => {
    // Arrange
    await renderPage();
    await chooseCollection("billing");
    fireEvent.change(textbox("Name"), { target: { value: "taken" } });
    await toParameters();
    fireEvent.change(textbox("replicas"), { target: { value: "3" } });
    fireEvent.change(combobox("environment"), { target: { value: "staging" } });
    await click("Next");
    // Act
    await click("Start");
    // Assert
    expect(currentStep()).toBe("1Collection (has problems)");
    expect(textbox("Name").getAttribute("aria-invalid")).toBe("true");
    expect(document.activeElement).toBe(textbox("Name"));
    const flagged = [...document.querySelectorAll(".wizard-steps [data-error]")].map(
      (li) => li.textContent,
    );
    expect(flagged).toEqual([
      "1Collection (has problems)",
      "Files (has problems)",
      "Parameters (has problems)",
    ]);
  });
});

describe("TestNewExecutionFocus", () => {
  test.each<[string, string]>([
    ["Next with nothing given: focus on the first field in error", "Name"],
  ])("%s", async (_, field) => {
    // Arrange
    await renderPage();
    button("Next").focus();
    // Act
    await click("Next");
    // Assert
    expect(document.activeElement).toBe(textbox(field));
  });

  test.each<[string, string[], string]>([
    ["Next to Files focuses its heading", ["Next"], "Files: "],
    ["Back to Collection focuses its heading", ["Next", "Back"], "Collection: "],
  ])("%s", async (_, clicks, heading) => {
    // Arrange
    await renderPage();
    await chooseCollection("billing");
    // Act
    for (const name of clicks) {
      await click(name);
    }
    // Assert
    expect(document.activeElement?.tagName).toBe("H2");
    expect(document.activeElement?.textContent).toStartWith(heading);
  });
});

describe("TestNewExecutionRescan", () => {
  const refused = new ApiError(400, {
    ...invalidRequest,
    detail: [{ field: "parameters.region", code: "INVALID_REQUEST", reason: "needs a value" }],
  });
  const region: CollectionParameter = {
    name: "region",
    numberOfScenarios: 1,
    schema: { type: "string" },
  };

  test.each<[string, boolean, boolean, string]>([
    ["the rescan lists the name: its input shows the error", true, true, ""],
    ["the rescan still misses it: the step says so", false, false, "needs a value"],
  ])("%s", async (_, lists, input, alert) => {
    // Arrange
    const first = arr(decodeCollectionParameter)(await golden("collection-parameter-list.json"));
    const answers = [first, lists ? [...first, region] : first];
    const listCollectionParameters = jest.fn(async () => listed(answers.shift() ?? []));
    await renderPage(
      fakeClient({
        listCollectionParameters,
        createExecution: async () => Promise.reject(refused),
      }),
    );
    await toParameters();
    fireEvent.change(textbox("replicas"), { target: { value: "3" } });
    fireEvent.change(combobox("environment"), { target: { value: "staging" } });
    await click("Next");
    // Act
    await click("Start");
    // Assert
    expect(listCollectionParameters).toHaveBeenCalledTimes(2);
    expect(currentStep()).toBe("3Parameters (has problems)");
    const field = screen.queryByRole("textbox", { name: "region", ...hidden });
    expect(field?.getAttribute("aria-invalid") === "true").toBe(input);
    expect(document.querySelector(".wizard-body [role=alert]")?.textContent ?? "").toBe(alert);
  });
});

describe("TestNewExecutionLeave", () => {
  test.each<[string]>([["Leave while Start is pending: the late answer is ignored"]])(
    "%s",
    async () => {
      // Arrange
      let answer: (e: Execution) => void = () => {};
      const createExecution = () => new Promise<Execution>((resolve) => (answer = resolve));
      await renderPage(fakeClient({ createExecution }));
      await toParameters();
      fireEvent.change(textbox("replicas"), { target: { value: "3" } });
      fireEvent.change(combobox("environment"), { target: { value: "staging" } });
      await click("Next");
      await act(async () => {
        button("Start").click();
      });
      await act(async () => {
        button("Cancel").click();
      });
      await act(async () => {
        button("Leave").click();
      });
      // Act
      await act(async () => {
        answer(created);
      });
      // Assert
      expect(window.location.pathname).toBe("/");
    },
  );

  test.each<[string, boolean, string, boolean, string]>([
    ["nothing chosen: Cancel goes home at once", false, "Cancel", false, "/"],
    ["a choice made: Cancel asks first", true, "Cancel", true, "/new"],
    ["a choice made: the breadcrumb asks first", true, "Home", true, "/new"],
  ])("%s", async (_, choose, control, asks, path) => {
    // Arrange
    await renderPage();
    if (choose) {
      await chooseCollection("billing");
    }
    // Act
    await act(async () => {
      (control === "Home" ? screen.getByRole("link", { name: "Home" }) : button(control)).click();
    });
    // Assert
    expect(leaveDialogOpen()).toBe(asks);
    expect(window.location.pathname).toBe(path);
  });

  test.each<[string, string, string]>([
    ["Stay keeps the choices", "Stay", "/new"],
    ["Leave goes where the click was going", "Leave", "/"],
  ])("%s", async (_, answer, path) => {
    // Arrange
    await renderPage();
    await chooseCollection("billing");
    await act(async () => {
      button("Cancel").click();
    });
    // Act
    await act(async () => {
      button(answer).click();
    });
    // Assert
    expect(leaveDialogOpen()).toBe(false);
    expect(window.location.pathname).toBe(path);
  });

  test.each<[string, boolean]>([
    ["nothing chosen: a reload is not held", false],
    ["a choice made: a reload asks the browser's question", true],
  ])("%s", async (_, choose) => {
    // Arrange
    await renderPage();
    if (choose) {
      await chooseCollection("billing");
    }
    const unload = new Event("beforeunload", { cancelable: true });
    // Act
    window.dispatchEvent(unload);
    // Assert
    expect(unload.defaultPrevented).toBe(choose);
  });
});
