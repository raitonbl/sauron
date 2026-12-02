import { afterEach, describe, expect, jest, test } from "bun:test";
import { join } from "node:path";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { type ApiClient, ApiError } from "../api/client";
import { decodeApiErrorBody, decodeValidation } from "../api/decoders";
import type { Validation } from "../api/types";
import { NewExecutionFiles } from "./new-execution-files";

const GOLDEN = join(import.meta.dir, "../../../cli/internal/console/web/rest/testdata/golden");

const golden = (name: string): Promise<unknown> => Bun.file(join(GOLDEN, name)).json();

const ok: Validation = decodeValidation(await golden("validation-ok.json"));
const invalid: Validation = decodeValidation(await golden("validation-invalid.json"));
// The validation lists the parameters file as a file with no scenario; its problems name no line.
const parametersFile = { path: "parameters.yaml", numberOfScenarios: 0 };
const withParameters: Validation = { ...ok, feature: [...(ok.feature ?? []), parametersFile] };
const parametersInvalid: Validation = {
  state: "INVALID",
  feature: [
    ...(ok.feature ?? []),
    {
      ...parametersFile,
      problem: [
        {
          type: "INVALID-PARAMETERS",
          reason: 'parameter "x": has no definition: a mapping of keywords',
        },
      ],
    },
  ],
};
const text = await Bun.file(join(GOLDEN, "collection-file.txt")).text();
const tooLarge = new ApiError(413, decodeApiErrorBody(await golden("error/FILE_TOO_LARGE.json")));
const notFound = new ApiError(404, decodeApiErrorBody(await golden("error/NOT_FOUND.json")));

// The step calls only readCollectionFile.
function clientReading(read: (collection: string, path: string) => Promise<string>): ApiClient {
  return { readCollectionFile: read } as unknown as ApiClient;
}

async function renderFiles(
  validation: Validation,
  read: (collection: string, path: string) => Promise<string> = async () => text,
  onCheck: () => void = () => {},
): Promise<void> {
  await act(async () => {
    render(
      <NewExecutionFiles
        client={clientReading(read)}
        collection="billing"
        validation={validation}
        busy={false}
        revision={0}
        onCheck={onCheck}
      />,
    );
  });
}

const fileRows = (): string[] =>
  within(screen.getByRole("region", { name: "Files of the collection" }))
    .getAllByRole("button")
    .map((b) => b.textContent ?? "");

const current = (): string =>
  document.querySelector('.wizard-file[aria-current="true"] .wizard-file-path')?.textContent ?? "";

afterEach(cleanup);

describe("TestNewExecutionFiles", () => {
  test.each<[string, Validation, string, string, string]>([
    [
      "OK: the status, each file's scenarios, the first file open",
      ok,
      "OK5 files, 27 scenarios. Every file is valid.",
      "gitlab/merge_request.feature7 scenarios",
      "gitlab/merge_request.feature",
    ],
    [
      "INVALID: the status, the failing file's problems, that file open",
      invalid,
      "INVALID1 problem in 1 of 5 files. Fix the file, then check again.Check again",
      "approvals.feature1 problem",
      "approvals.feature",
    ],
    [
      "the parameters file: listed with no scenario count",
      withParameters,
      "OK6 files, 27 scenarios. Every file is valid.",
      "parameters.yaml",
      "gitlab/merge_request.feature",
    ],
    [
      "the parameters file with a problem: its count, that file open",
      parametersInvalid,
      "INVALID1 problem in 1 of 6 files. Fix the file, then check again.Check again",
      "parameters.yaml1 problem",
      "parameters.yaml",
    ],
  ])("%s", async (_, validation, status, row, open) => {
    // Arrange
    // Act
    await renderFiles(validation);
    // Assert
    expect(screen.getAllByRole("status")[0]?.textContent).toBe(status);
    expect(fileRows()).toContain(row);
    expect(current()).toBe(open);
    expect(screen.getByRole("region", { name: `Content of ${open}` })).toBeDefined();
  });

  test.each<[string]>([["selecting a file reads it into the viewer, numbered and highlighted"]])(
    "%s",
    async () => {
      // Arrange
      const read = jest.fn(async (_c: string, _p: string) => text);
      await renderFiles(ok, read);
      // Act
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /^release\/tags\.feature/ }));
      });
      // Assert
      expect(read).toHaveBeenLastCalledWith("billing", "release/tags.feature");
      const viewer = screen.getByRole("region", { name: "Content of release/tags.feature" });
      const numbers = [...viewer.querySelectorAll(".file-line-number")].map((n) => n.textContent);
      expect(numbers).toEqual(["1", "2", "3", "4"]);
      const kinds = [...viewer.querySelectorAll("[class^=gherkin-]")].map((n) => [
        n.className,
        n.textContent,
      ]);
      expect(kinds).toEqual([
        ["gherkin-keyword", "Feature:"],
        ["gherkin-keyword", "Scenario:"],
        ["gherkin-keyword", "Given"],
        ["gherkin-string", '"{{ .Parameters.version }}"'],
      ]);
    },
  );

  test.each<[string]>([["the parameters file: plain text, its problem at no line"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await renderFiles(parametersInvalid);
      // Assert
      const viewer = screen.getByRole("region", { name: "Content of parameters.yaml" });
      expect(viewer.querySelectorAll("[class^=gherkin-], .file-line-problem")).toHaveLength(0);
      const problem = screen.getByRole("button", { name: /^INVALID-PARAMETERS/ });
      expect(problem.querySelector(".wizard-problem-where")?.textContent).toBe("parameters.yaml");
    },
  );

  test.each<[string, ApiError, string]>([
    ["413: the file is too large to show", tooLarge, "This file is larger than 1 MiB"],
    ["404: the file is gone", notFound, "This file is no longer in the collection"],
  ])("%s", async (_, error, message) => {
    // Arrange
    // Act
    await renderFiles(ok, async () => Promise.reject(error));
    // Assert
    const viewer = screen.getByRole("region", { name: "gitlab/merge_request.feature" });
    expect(within(viewer).getByRole("status").textContent).toContain(message);
  });

  test.each<[string, string, string[]]>([
    [
      "filter by name, any case",
      "GITLAB",
      ["gitlab/merge_request.feature", "gitlab/schedules.feature"],
    ],
    ["filter matching nothing", "zzz", []],
  ])("%s", async (_, query, expected) => {
    // Arrange
    await renderFiles(ok);
    // Act
    fireEvent.change(screen.getByRole("searchbox", { name: "Filter files" }), {
      target: { value: query },
    });
    // Assert
    const paths = [...document.querySelectorAll(".wizard-file .wizard-file-path")].map(
      (p) => p.textContent,
    );
    expect(paths).toEqual(expected);
  });

  test.each<[string]>([["INVALID: Problems lists type, file:line and reason; Check again asks"]])(
    "%s",
    async () => {
      // Arrange
      const onCheck = jest.fn(() => {});
      await renderFiles(invalid, async () => text, onCheck);
      // Act
      fireEvent.click(screen.getByRole("button", { name: "Check again" }));
      // Assert
      expect(onCheck).toHaveBeenCalledTimes(1);
      const problems = screen.getByRole("region", { name: "Problems" });
      expect(
        within(problems)
          .getAllByRole("listitem")
          .map((li) => li.textContent),
      ).toEqual([
        'UNDEFINED-STEPapprovals.feature:14no sentence matches "the approver \\"lead\\" approves the job"',
      ]);
    },
  );

  test.each<[string, string, string, number[]]>([
    [
      "a problem row opens its file, marks its line and focuses it",
      "release/tags.feature",
      "approvals.feature",
      [14],
    ],
  ])("%s", async (_, first, file, marked) => {
    // Arrange
    const long = Array.from({ length: 20 }, (_, i) => `# line ${i + 1}`).join("\n");
    await renderFiles(invalid, async () => long);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: new RegExp(`^${first}`) }));
    });
    // Act
    await act(async () => {
      fireEvent.click(
        within(screen.getByRole("region", { name: "Problems" })).getByRole("button", {
          name: /^UNDEFINED-STEP/,
        }),
      );
    });
    // Assert
    expect(current()).toBe(file);
    const viewer = screen.getByRole("region", { name: `Content of ${file}` });
    const problems = [...viewer.querySelectorAll(".file-line-problem .file-line-number")].map((n) =>
      Number(n.textContent),
    );
    expect(problems).toEqual(marked);
    expect(document.activeElement?.id).toBe(`line-${marked[0]}`);
  });

  test.each<[string]>([["Check again turning OK: focus goes to the status, not the page"]])(
    "%s",
    async () => {
      // Arrange
      const props = { client: clientReading(async () => text), collection: "billing", revision: 0 };
      const { rerender } = render(
        <NewExecutionFiles {...props} validation={invalid} busy={true} onCheck={() => {}} />,
      );
      screen.getByRole("button", { name: "Check again" }).focus();
      // Act
      await act(async () => {
        rerender(<NewExecutionFiles {...props} validation={ok} busy={false} onCheck={() => {}} />);
      });
      // Assert
      expect(document.activeElement).toBe(screen.getAllByRole("status")[0] ?? null);
    },
  );

  test.each<[string]>([["OK: no Check again and no Problems"]])("%s", async () => {
    // Arrange
    // Act
    await renderFiles(ok);
    // Assert
    expect(screen.queryByRole("button", { name: "Check again" })).toBeNull();
    expect(screen.queryByRole("region", { name: "Problems" })).toBeNull();
  });
});
