import { afterEach, describe, expect, jest, mock, test } from "bun:test";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import { golden, settle } from "../../tests/live";
import type { ApiClient } from "../api/client";
import { arr } from "../api/decode";
import { decodeExecution, decodeProject } from "../api/decoders";
import type { Execution, Project } from "../api/types";
import { ReportDialog } from "./report-dialog";

async function execution(name: string): Promise<Execution> {
  const found = arr(decodeExecution)(await golden("execution-list.json")).find(
    (e) => e.name === name,
  );
  if (found === undefined) {
    throw new Error(`execution-list.json has no ${name}`);
  }
  return found;
}

const project: Project = decodeProject(await golden("project.json"));

const clientWith = (getProject: () => Promise<Project>): ApiClient =>
  ({ getProject }) as unknown as ApiClient;

const originalClipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");

afterEach(() => {
  cleanup();
  if (originalClipboard !== undefined) {
    Object.defineProperty(navigator, "clipboard", originalClipboard);
  }
});

describe("TestReportDialog", () => {
  test.each<[string, () => Promise<Project>, string, string | undefined]>([
    [
      "the project as its Git source on its branch, and pinned at the commit the execution ran",
      async () => project,
      "git::https://git.example/acme/ci.git//features?ref=main",
      "git::https://git.example/acme/ci.git//features?ref=0123abcdef0123abcdef0123abcdef0123abcdef",
    ],
    [
      "the project unknown: the execution's own path, once",
      async () => {
        throw new Error("gone");
      },
      "https://git.example/acme/ci.git",
      undefined,
    ],
  ])("%s", async (_, getProject, location, pinned) => {
    // Arrange
    const subject = {
      ...(await execution("Release check")),
      project: "ci",
      path: "https://git.example/acme/ci.git",
      commit: "0123abcdef0123abcdef0123abcdef0123abcdef",
    };

    // Act
    render(<ReportDialog client={clientWith(getProject)} execution={subject} onClose={() => {}} />);
    await act(settle);

    // Assert
    const dialog = screen.getByRole("dialog", { name: "Access the report", hidden: true });
    expect(within(dialog).getByText("Release check")).toBeDefined();
    // The dialog has no main action: Copy and Close are plain buttons.
    expect(dialog.querySelector(".button-primary")).toBeNull();
    expect(screen.getByLabelText<HTMLInputElement>("Project").value).toBe(location);
    expect(screen.queryByLabelText<HTMLInputElement>("Commit")?.value).toBe(pinned);
    expect(screen.getByLabelText<HTMLInputElement>("Report").value).toBe(subject.reportDirectory);
    expect(screen.getByLabelText<HTMLInputElement>("Report").readOnly).toBe(true);
    expect(screen.getByRole("status", { hidden: true }).textContent).toBe(
      "READYWritten while the execution ran. It is kept until the execution is removed.",
    );
  });

  test.each<[string, string, boolean, string]>([
    ["Copy the project URI", "Copy the project URI", false, "Project URI copied."],
    ["Copy the commit URI", "Copy the commit URI", false, "Commit URI copied."],
    ["Copy the report URI", "Copy the report URI", false, "Report URI copied."],
    ["the clipboard refuses", "Copy the project URI", true, "Could not copy the project URI."],
  ])("%s", async (_, button, refused, announced) => {
    // Arrange
    const writeText = mock(async (_: string) => {
      if (refused) {
        throw new Error("denied");
      }
    });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const subject = { ...(await execution("Release check")), commit: "0123abc" };
    render(
      <ReportDialog
        client={clientWith(async () => project)}
        execution={subject}
        onClose={() => {}}
      />,
    );
    await act(settle);

    // Act
    await act(async () => {
      screen.getByRole("button", { name: button, hidden: true }).click();
    });

    // Assert
    const field = button.includes("report")
      ? "Report"
      : button.includes("commit")
        ? "Commit"
        : "Project";
    const written = screen.getByLabelText<HTMLInputElement>(field).value;
    expect(writeText).toHaveBeenCalledWith(written);
    expect(document.querySelector('[aria-live="polite"]')?.textContent).toBe(announced);
  });

  test.each<[string]>([["Close closes"]])("%s", async () => {
    // Arrange
    const onClose = jest.fn();
    render(
      <ReportDialog
        client={clientWith(async () => project)}
        execution={await execution("Release check")}
        onClose={onClose}
      />,
    );

    // Act
    act(() => screen.getByRole("button", { name: "Close", hidden: true }).click());

    // Assert
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
