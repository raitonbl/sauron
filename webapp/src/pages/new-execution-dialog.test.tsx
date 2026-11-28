import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { type ApiClient, ApiError } from "../api/client";
import { decodeApiErrorBody, decodeExecution, decodeInfo, decodeValidation } from "../api/decoders";
import type { ExecutionCreate, Info } from "../api/types";
import type { Route } from "../lib/route";
import { NewExecutionDialog } from "./new-execution-dialog";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/server/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const info: Info = decodeInfo(await golden("info.json"));

// The dialog calls only validate and createExecution.
function fakeClient(): ApiClient {
  return {
    validate: async (path: string) => {
      if (path === "/x/missing") {
        throw new ApiError(404, decodeApiErrorBody(await golden("error/PATH_NOT_FOUND.json")));
      }
      return decodeValidation(
        await golden(path === "/x/invalid" ? "validation-invalid.json" : "validation-ok.json"),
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

async function fillDetails(name: string, path: string): Promise<void> {
  type(textbox("Name"), name);
  type(textbox("Collection"), path);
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
  test.each<[string]>([["Collection and Report are text inputs, nothing is named Choose"]])(
    "%s",
    () => {
      // Arrange
      // Act
      renderDialog();
      // Assert
      expect(textbox("Collection")).toBeDefined();
      expect(textbox("Report")).toBeDefined();
      expect(screen.queryByRole("button", { name: /choose/i, ...hidden })).toBeNull();
      expect(currentStep()).toContain("Details");
    },
  );

  test.each<[string]>([["PATH_NOT_FOUND: reason under Collection, stays on Details"]])(
    "%s",
    async () => {
      // Arrange
      renderDialog();
      // Act
      await fillDetails("Release check", "/x/missing");
      // Assert
      expect(fieldText(textbox("Collection"))).toContain("the path does not exist");
      expect(textbox("Collection").getAttribute("aria-invalid")).toBe("true");
      expect(currentStep()).toContain("Details");
    },
  );

  test.each<[string]>([["INVALID: the files list the problem, Next is disabled"]])(
    "%s",
    async () => {
      // Arrange
      renderDialog();
      // Act
      await fillDetails("Release check", "/x/invalid");
      // Assert
      const dialog = document.querySelector("dialog")?.textContent ?? "";
      expect(dialog).toContain("The feature files in /x/invalid that will run.");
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
      await fillDetails("Release check", "/home/dev/cli/features");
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
    },
  );

  test.each<[string]>([["name taken: shows every detail at its field"]])("%s", async () => {
    // Arrange
    renderDialog();
    await fillDetails("taken", "/home/dev/cli/features");
    await click("Next");
    // Act
    await click("Start");
    // Assert
    expect(currentStep()).toContain("Details");
    expect(stepItem("Details").dataset.error).toBe("true");
    expect(stepItem("Configuration").dataset.error).toBe("true");
    expect(fieldText(textbox("Name"))).toContain("used by a live execution");
    expect(fieldText(textbox("Collection"))).toContain("1 file has problems");
    await click("Next");
    await click("Next");
    const concurrency = screen.getByRole("spinbutton", { name: "Maximum concurrency", ...hidden });
    expect(fieldText(concurrency)).toContain("above the limit of 10");
  });

  test.each<[string]>([["free name: navigates to the execution"]])("%s", async () => {
    // Arrange
    const navigate = jest.fn((_to: Route) => {});
    renderDialog(navigate);
    await fillDetails("Release check", "/home/dev/cli/features");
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
});
