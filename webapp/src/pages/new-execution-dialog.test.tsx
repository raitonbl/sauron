import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { type ApiClient, ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeCollection,
  decodeExecution,
  decodeInfo,
  decodeValidation,
} from "../api/decoders";
import type { ExecutionCreate, Info } from "../api/types";
import type { Route } from "../lib/route";
import { NewExecutionDialog } from "./new-execution-dialog";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));

// The dialog calls only listCollections, validate and createExecution. smoke is missing on
// validation, deploy is invalid, billing is valid.
function fakeClient(): ApiClient {
  return {
    listCollections: async () => {
      const items = arr(decodeCollection)(await golden("collection-list.json"));
      return { items, totalCount: items.length, resultCount: items.length };
    },
    validate: async (collection: string) => {
      if (collection === "smoke") {
        throw new ApiError(404, decodeApiErrorBody(await golden("error/PATH_NOT_FOUND.json")));
      }
      return decodeValidation(
        await golden(collection === "deploy" ? "validation-invalid.json" : "validation-ok.json"),
      );
    },
    createExecution: async (body: ExecutionCreate) => {
      if (body.name === "taken") {
        throw new ApiError(400, decodeApiErrorBody(await golden("error/INVALID_REQUEST.json")));
      }
      return decodeExecution(await golden("execution.json"));
    },
  } as unknown as ApiClient;
}

// Content inside a modal <dialog> is hidden to role queries in happy-dom.
const hidden = { hidden: true } as const;

function textbox(name: string): HTMLInputElement {
  return screen.getByRole("textbox", { name, ...hidden });
}

function button(name: string): HTMLButtonElement {
  return screen.getByRole("button", { name, ...hidden });
}

function fieldText(input: HTMLElement): string {
  return input.closest(".field")?.textContent ?? "";
}

function stepItem(label: string): HTMLElement {
  const item = [...document.querySelectorAll<HTMLElement>(".wizard-steps li")].find((li) =>
    li.textContent?.includes(label),
  );
  if (item === undefined) {
    throw new Error(`no step ${label}`);
  }
  return item;
}

function type(input: HTMLElement, value: string): void {
  fireEvent.change(input, { target: { value } });
}

// Waits out validate and createExecution, which read fixture files and outlast one act.
async function click(name: string): Promise<void> {
  await act(async () => {
    button(name).click();
  });
  await waitFor(() =>
    expect(document.querySelector(".wizard")?.getAttribute("aria-busy")).toBe("false"),
  );
}

async function fillDetails(name: string, collection: string): Promise<void> {
  type(textbox("Name"), name);
  await act(async () => {
    button("Choose").click();
  });
  // listCollections reads a fixture file, which outlasts one act.
  fireEvent.click(await screen.findByRole("radio", { name: collection, ...hidden }));
  type(textbox("Report"), "/home/dev/cli/reports/release-check");
  await click("Next");
}

function currentStep(): string {
  return document.querySelector('[aria-current="step"]')?.textContent ?? "";
}

function renderDialog(navigate: (to: Route) => void = () => {}): void {
  render(
    <NewExecutionDialog client={fakeClient()} info={info} onClose={() => {}} navigate={navigate} />,
  );
}

afterEach(cleanup);

describe("TestNewExecutionDialog", () => {
  test.each<[string]>([["Collection is a Choose button, Report a text input"]])("%s", () => {
    // Arrange
    // Act
    renderDialog();
    // Assert
    expect(button("Choose").getAttribute("aria-expanded")).toBe("false");
    expect(document.querySelector(".wizard-pick-value")?.textContent).toBe("No collection chosen");
    expect(textbox("Report")).toBeDefined();
    expect(currentStep()).toContain("Details");
  });

  test.each<[string]>([["PATH_NOT_FOUND: reason under Collection, stays on Details"]])(
    "%s",
    async () => {
      // Arrange
      renderDialog();
      // Act
      await fillDetails("Release check", "smoke");
      // Assert
      expect(fieldText(button("Choose"))).toContain("the path does not exist");
      expect(button("Choose").getAttribute("aria-invalid")).toBe("true");
      expect(currentStep()).toContain("Details");
    },
  );

  test.each<[string]>([["INVALID: the files list the problem, Next is disabled"]])(
    "%s",
    async () => {
      // Arrange
      renderDialog();
      // Act
      await fillDetails("Release check", "deploy");
      // Assert
      const dialog = document.querySelector("dialog")?.textContent ?? "";
      expect(dialog).toContain("The feature files in deploy that will run.");
      expect(dialog).toContain("approvals.feature:14");
      expect(dialog).toContain('no sentence matches "the approver \\"lead\\" approves the job"');
      expect(dialog).toContain("1 validation error in 1 file");
      expect(dialog).toContain("5 files, 27 scenarios. 4 files are valid.");
      expect(dialog).toContain("Fix the problems, then go back and try again.");
      expect(button("Next").disabled).toBe(true);
    },
  );

  test.each<[string]>([["valid: Configuration's maximum is the server's limit"]])(
    "%s",
    async () => {
      // Arrange
      renderDialog();
      await fillDetails("Release check", "billing");
      // Act
      await click("Next");
      // Assert
      const input = screen.getByRole<HTMLInputElement>("spinbutton", {
        name: "Maximum concurrency",
        ...hidden,
      });
      expect(input.max).toBe(String(info.maximumConcurrency));
      expect(input.min).toBe("1");
      expect(input.value).toBe("1");
      expect(document.querySelector("dialog")?.textContent).toContain(
        "5 files, 27 scenarios. 5 files are valid.",
      );
      expect(document.querySelector(".wizard-facts")?.textContent).toContain("Collectionbilling");
    },
  );

  test.each<[string]>([["name taken: shows every detail at its field"]])("%s", async () => {
    // Arrange
    renderDialog();
    await fillDetails("taken", "billing");
    await click("Next");
    // Act
    await click("Start");
    // Assert
    expect(currentStep()).toContain("Details");
    expect(stepItem("Details").dataset.error).toBe("true");
    expect(stepItem("Configuration").dataset.error).toBe("true");
    expect(fieldText(textbox("Name"))).toContain("used by a live execution");
    expect(fieldText(button("Choose"))).toContain("1 file has problems");
    await click("Next");
    await click("Next");
    const concurrency = screen.getByRole("spinbutton", { name: "Maximum concurrency", ...hidden });
    expect(fieldText(concurrency)).toContain("above the limit of 10");
  });

  test.each<[string]>([["blank name: Next still validates, Start waits, the error is on Name"]])(
    "%s",
    async () => {
      // Arrange
      renderDialog();
      await fillDetails("", "billing");
      // Act
      await click("Next");
      // Assert
      expect(currentStep()).toContain("Configuration");
      expect(stepItem("Details").dataset.error).toBe("true");
      expect(button("Start").disabled).toBe(true);
      await click("Back");
      await click("Back");
      expect(fieldText(textbox("Name"))).toContain("is required");
      expect(textbox("Name").getAttribute("aria-invalid")).toBe("true");
    },
  );

  test.each<[string]>([["free name: navigates to the execution"]])("%s", async () => {
    // Arrange
    const navigate = jest.fn((_to: Route) => {});
    renderDialog(navigate);
    await fillDetails("Release check", "billing");
    await click("Next");
    // Act
    await act(async () => {
      button("Start").click();
    });
    // Assert
    const created = decodeExecution(await golden("execution.json"));
    await waitFor(() => expect(navigate).toHaveBeenCalledTimes(1));
    expect(navigate).toHaveBeenCalledWith({ page: "execution", executionId: created.id });
  });

  test.each<[string]>([["validation in flight: the picker is locked until it answers"]])(
    "%s",
    async () => {
      // Arrange
      let answer: (validation: unknown) => void = () => {};
      const client = {
        ...fakeClient(),
        validate: () => new Promise((resolve) => (answer = resolve)).then(decodeValidation),
      } as unknown as ApiClient;
      render(
        <NewExecutionDialog client={client} info={info} onClose={() => {}} navigate={() => {}} />,
      );
      type(textbox("Name"), "Release check");
      await act(async () => {
        button("Choose").click();
      });
      fireEvent.click(await screen.findByRole("radio", { name: "billing", ...hidden }));
      type(textbox("Report"), "/home/dev/cli/reports/release-check");
      // Act
      await act(async () => {
        button("Next").click();
      });
      const locked = [button("Choose"), ...screen.getAllByRole("radio", hidden)].map((e) =>
        e.matches(":disabled"),
      );
      const ok = await golden("validation-ok.json");
      await act(async () => answer(ok));
      // Assert
      expect(locked).toEqual([true, true, true, true]);
      expect(currentStep()).toContain("Files");
    },
  );
});
