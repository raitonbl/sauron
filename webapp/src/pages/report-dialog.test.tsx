import { afterEach, describe, expect, jest, mock, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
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
  test.each<[string, () => Promise<Project>, string]>([
    [
      "the project as its Git source at the commit the execution ran",
      async () => project,
      "git::https://git.example/acme/ci.git//features?ref=0123abcdef0123abcdef0123abcdef0123abcdef",
    ],
    [
      "the project unknown: the execution's own path",
      async () => {
        throw new Error("gone");
      },
      "https://git.example/acme/ci.git",
    ],
  ])("%s", async (_, getProject, location) => {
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
    expect(screen.getByRole("dialog", { name: "Access the Report", hidden: true })).toBeDefined();
    expect(screen.getByLabelText<HTMLInputElement>("Project").value).toBe(location);
    expect(screen.getByLabelText<HTMLInputElement>("Report").value).toBe(subject.reportDirectory);
    expect(screen.getByLabelText<HTMLInputElement>("Report").readOnly).toBe(true);
    expect(screen.getByRole("status", { hidden: true }).textContent).toBe(
      "READYWritten while the execution ran. It is kept until the execution is removed.",
    );
  });

  test.each<[string, string, boolean, string]>([
    ["Copy the project path", "Copy the project path", false, "Project path copied."],
    ["Copy the report path", "Copy the report path", false, "Report path copied."],
    ["the clipboard refuses", "Copy the project path", true, "Could not copy the project path."],
  ])("%s", async (_, button, refused, announced) => {
    // Arrange
    const writeText = mock(async (_: string) => {
      if (refused) {
        throw new Error("denied");
      }
    });
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const subject = await execution("Release check");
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
    const written = button.includes("report")
      ? subject.reportDirectory
      : screen.getByLabelText<HTMLInputElement>("Project").value;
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
