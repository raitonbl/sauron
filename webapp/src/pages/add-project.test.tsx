import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import { type ApiClient, ApiError } from "../api/client";
import { decodeApiErrorBody, decodeProject, decodeRepositoryTree } from "../api/decoders";
import { AddProjectPage } from "./add-project";

const tree = decodeRepositoryTree(await golden("repository-tree.json"));
const project = decodeProject(await golden("project.json"));
const added = (await golden("project-add.json")) as Record<string, unknown>;

function clientWith(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    browseRepository: async () => tree,
    addProject: async () => project,
    ...overrides,
  } as unknown as ApiClient;
}

async function fetchRepository(client: ApiClient, ref = ""): Promise<void> {
  render(<AddProjectPage client={client} />);
  fireEvent.change(screen.getByLabelText(/^URI/), {
    target: { value: "https://git.example/acme/ci.git" },
  });
  if (ref !== "") {
    fireEvent.change(screen.getByLabelText("Ref"), { target: { value: ref } });
  }
  await act(async () => screen.getByRole("button", { name: "Fetch" }).click());
}

beforeEach(() => {
  window.history.replaceState(null, "", "/add-project");
});

afterEach(cleanup);

describe("TestAddProjectPage", () => {
  test.each<[string]>([["fetching lists the folders that hold an index, and says the commit"]])(
    "%s",
    async () => {
      // Arrange
      const browseRepository = jest.fn(async (_uri: string, _ref: string) => tree);

      // Act
      await fetchRepository(clientWith({ browseRepository }));

      // Assert
      expect(browseRepository).toHaveBeenCalledWith("https://git.example/acme/ci.git", "main");
      expect(await screen.findByRole("radio", { name: /features/ })).toBeDefined();
      expect(screen.getAllByRole("radio")).toHaveLength(1);
      expect(document.body.textContent).toContain(`at ${tree.commit.slice(0, 7)}`);
      expect(document.body.textContent).toContain("1 project in this repository");
      expect(screen.getByRole("button", { name: "Fetch again" })).toBeDefined();
    },
  );

  test.each<[string]>([["a ref typed is the ref asked for"]])("%s", async () => {
    // Arrange
    const browseRepository = jest.fn(async (_uri: string, _ref: string) => tree);

    // Act
    await fetchRepository(clientWith({ browseRepository }), "release");

    // Assert
    expect(browseRepository).toHaveBeenCalledWith("https://git.example/acme/ci.git", "release");
  });

  test.each<[string]>([["a repository git refuses: the reason, nothing to pick"]])(
    "%s",
    async () => {
      // Arrange
      const failure = new ApiError(400, decodeApiErrorBody(await golden("error/GIT_FAILED.json")));
      const browseRepository = async () => {
        throw failure;
      };

      // Act
      await fetchRepository(clientWith({ browseRepository }));

      // Assert
      expect(screen.getByRole("status").textContent).toContain("git failed");
      expect(screen.queryByRole("radio")).toBeNull();
    },
  );

  test.each<[string]>([["a repository with no index: told"]])("%s", async () => {
    // Arrange
    const empty = { ...tree, folder: [{ path: "", numberOfFeatures: 0, index: false }] };

    // Act
    await fetchRepository(clientWith({ browseRepository: async () => empty }));

    // Assert
    expect(screen.getByText("No folder of this repository holds an index file.")).toBeDefined();
  });

  test.each<[string]>([["picking a folder fills the details from its index"]])("%s", async () => {
    // Arrange
    await fetchRepository(clientWith());

    // Act
    fireEvent.click(await screen.findByRole("radio", { name: /features/ }));

    // Assert
    expect(screen.getByLabelText<HTMLInputElement>(/^Name/).value).toBe("ci");
    expect(screen.getByLabelText<HTMLInputElement>(/^Description/).value).toBe(
      "CI pipelines of Acme",
    );
    expect(screen.getByLabelText<HTMLInputElement>(/^Tags/).value).toBe("release, smoke");
  });

  test.each<[string]>([
    ["Add project sends the source, the folder and the details edited, then opens the project"],
  ])("%s", async () => {
    // Arrange
    const addProject = jest.fn(async (_body: unknown) => project);
    await fetchRepository(clientWith({ addProject }));
    fireEvent.click(await screen.findByRole("radio", { name: /features/ }));
    fireEvent.change(screen.getByLabelText(/^Tags/), { target: { value: "Release, smoke" } });

    // Act
    await act(async () => screen.getByRole("button", { name: "Add project" }).click());

    // Assert
    expect(addProject).toHaveBeenCalledWith(added);
    expect(window.location.pathname).toBe("/project/ci");
  });

  test.each<[string]>([["a name another project has: the refusal sits under the name"]])(
    "%s",
    async () => {
      // Arrange
      const refused = new ApiError(409, {
        code: "PROJECT_NAME_TAKEN",
        reason: "the project cannot be added",
        detail: [{ field: "name", code: "PROJECT_NAME_TAKEN", reason: "another project has it" }],
      });
      const addProject = async () => {
        throw refused;
      };
      await fetchRepository(clientWith({ addProject }));
      fireEvent.click(await screen.findByRole("radio", { name: /features/ }));

      // Act
      await act(async () => screen.getByRole("button", { name: "Add project" }).click());

      // Assert
      expect(document.querySelector(".field-errors")?.textContent).toBe("another project has it");
      expect(window.location.pathname).toBe("/add-project");
    },
  );

  test.each<[string]>([["a refusal that names no field: told as a notice"]])("%s", async () => {
    // Arrange
    const failure = new ApiError(400, decodeApiErrorBody(await golden("error/GIT_FAILED.json")));
    const addProject = async () => {
      throw failure;
    };
    await fetchRepository(clientWith({ addProject }));
    fireEvent.click(await screen.findByRole("radio", { name: /features/ }));

    // Act
    await act(async () => screen.getByRole("button", { name: "Add project" }).click());

    // Assert
    expect(screen.getByRole("alert").textContent).toContain("git failed");
  });

  test.each<[string]>([["changing the URI forgets what was fetched"]])("%s", async () => {
    // Arrange
    await fetchRepository(clientWith());
    await screen.findByRole("radio", { name: /features/ });

    // Act
    fireEvent.change(screen.getByLabelText(/^URI/), {
      target: { value: "https://git.example/other.git" },
    });

    // Assert
    expect(screen.queryByRole("radio")).toBeNull();
  });

  test.each<[string]>([["an answer for an edited URI is dropped"]])("%s", async () => {
    // Arrange
    let answer: (value: typeof tree) => void = () => undefined;
    const browseRepository = () =>
      new Promise<typeof tree>((resolve) => {
        answer = resolve;
      });
    await fetchRepository(clientWith({ browseRepository }));
    fireEvent.change(screen.getByLabelText(/^URI/), {
      target: { value: "https://git.example/other.git" },
    });

    // Act
    await act(async () => answer(tree));

    // Assert
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getByRole("button", { name: "Fetch" })).toBeDefined();
  });
});
