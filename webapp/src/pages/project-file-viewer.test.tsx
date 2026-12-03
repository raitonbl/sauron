import { afterEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import { type ApiClient, ApiError } from "../api/client";
import { decodeApiErrorBody } from "../api/decoders";
import { ProjectFileViewer } from "./project-file-viewer";

const text = await Bun.file(
  `${import.meta.dir}/../../../cli/internal/console/server/rest/testdata/golden/project-file.txt`,
).text();

const failure = async (status: number, code: string): Promise<ApiError> =>
  new ApiError(status, decodeApiErrorBody(await golden(`error/${code}.json`)));

async function show(
  read: (project: string, path: string, commit?: string) => Promise<string>,
  props: Partial<Parameters<typeof ProjectFileViewer>[0]> = {},
): Promise<void> {
  await act(async () => {
    render(
      <ProjectFileViewer
        client={{ readProjectFile: read } as unknown as ApiClient}
        project="ci"
        commit="4f2a"
        path="deploy.feature"
        revision={0}
        problems={[]}
        {...props}
      />,
    );
  });
}

afterEach(cleanup);

describe("TestProjectFileViewer", () => {
  test.each<[string]>([["reads the file of the project at the commit and draws its lines"]])(
    "%s",
    async () => {
      // Arrange
      const read = jest.fn(async (_p: string, _f: string, _c?: string) => text);

      // Act
      await show(read);

      // Assert
      expect(read).toHaveBeenCalledWith("ci", "deploy.feature", "4f2a");
      expect(screen.getByRole("region", { name: "Content of deploy.feature" })).toBeDefined();
      expect(document.querySelectorAll(".file-line")).toHaveLength(4);
      expect(screen.getByText("Read only")).toBeDefined();
    },
  );

  test.each<[string]>([["a line with a problem is marked"]])("%s", async () => {
    // Arrange
    // Act
    await show(async () => text, { problems: [3] });

    // Assert
    const marked = document.querySelectorAll(".file-line-problem");
    expect(marked).toHaveLength(1);
    expect(marked[0]?.textContent).toContain("(has a problem)");
  });

  test.each<[string, number, string, string]>([
    ["too large", 413, "FILE_TOO_LARGE", "This file is larger than 1 MiB, too large to show."],
    ["gone", 404, "NOT_FOUND", "This file is no longer in the project. Check again."],
    [
      "the commit changed",
      409,
      "COMMIT_CHANGED",
      "The project changed after it was fetched. Fetch again.",
    ],
  ])("%s: told in words", async (_, status, code, want) => {
    // Arrange
    const error = await failure(status, code);

    // Act
    await show(async () => {
      throw error;
    });

    // Assert
    expect(screen.getByRole("status").textContent).toBe(want);
  });
});
