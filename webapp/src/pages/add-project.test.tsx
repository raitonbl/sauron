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

// The sentence beside a locked button that says why it is locked.
const reasonOf = (button: HTMLElement): string | null | undefined =>
  document.getElementById(button.getAttribute("aria-describedby") ?? "")?.textContent;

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

  test.each<[string, "AUTH" | "REF" | undefined, string]>([
    [
      "with no cause: git's own words",
      undefined,
      "FAILEDCould not fetch main: git: fatal: repository 'https://git.example/acme/ci.git/' not found",
    ],
    [
      "its credentials: what to check",
      "AUTH",
      "FAILEDCould not fetch main: the repository refused the Git credentials of this machine. Check that this machine can read the repository, then fetch again. Nothing is entered here.",
    ],
    [
      "its ref: what to check",
      "REF",
      "FAILEDCould not fetch main: the repository has no such branch, tag or commit. Check the ref, then fetch again.",
    ],
  ])("a repository git refuses, %s; nothing to pick", async (_, cause, told) => {
    // Arrange
    const body = decodeApiErrorBody(await golden("error/GIT_FAILED.json"));
    const failure = new ApiError(400, cause === undefined ? body : { ...body, cause });
    const browseRepository = async () => {
      throw failure;
    };

    // Act
    await fetchRepository(clientWith({ browseRepository }));

    // Assert
    expect(screen.getByRole("alert").textContent).toBe(told);
    expect(screen.queryByRole("radio")).toBeNull();
    expect(screen.getByRole("button", { name: "Fetch again" })).toBeDefined();
    expect(reasonOf(screen.getByRole("button", { name: "Add project" }))).toBe(
      "Fetch the repository to pick a project",
    );
  });

  test.each<[string]>([
    ["while it fetches: the button says so, and the ref and the host are named"],
  ])("%s", async () => {
    // Arrange
    const browseRepository = () => new Promise<typeof tree>(() => {});

    // Act
    await fetchRepository(clientWith({ browseRepository }));

    // Assert
    expect(screen.getByRole("status").textContent).toBe(
      "FETCHINGFetching main from git.example. This can take a minute for a large repository.",
    );
    expect(screen.getByRole("button", { name: "Fetching" }).hasAttribute("disabled")).toBe(true);
  });

  test.each<[string, boolean, string]>([
    ["before a fetch", false, "Fetch the repository to pick a project"],
    ["before a folder is picked", true, "Pick a project folder"],
  ])("Add project is locked %s and says why; Cancel goes Home", async (_, fetch, reason) => {
    // Arrange
    const addProject = jest.fn(async (_body: unknown) => project);

    // Act
    if (fetch) {
      await fetchRepository(clientWith({ addProject }));
    } else {
      render(<AddProjectPage client={clientWith({ addProject })} />);
    }
    const add = screen.getByRole("button", { name: "Add project" });
    await act(async () => add.click());

    // Assert
    expect(add.getAttribute("aria-disabled")).toBe("true");
    expect(reasonOf(add)).toBe(reason);
    expect(addProject).not.toHaveBeenCalled();
    expect(screen.getByRole("link", { name: "Cancel" }).getAttribute("href")).toBe("/");
  });

  test.each<[string]>([
    ["the folders are a tree: one on the way to a project is open, any other opens on a click"],
  ])("%s", async () => {
    // Arrange
    const plain = { numberOfFeatures: 0, index: false };
    const nested = {
      ...tree,
      folder: [
        { path: "", ...plain },
        { path: ".github", ...plain },
        { path: ".github/workflows", ...plain },
        { path: "ci", ...plain },
        ...tree.folder.filter((f) => f.index).map((f) => ({ ...f, path: `ci/${f.path}` })),
        { path: "docs", ...plain },
      ],
    };
    await fetchRepository(clientWith({ browseRepository: async () => nested }));
    const closed = screen.getByRole("button", { name: ".github" });
    expect(closed.getAttribute("aria-expanded")).toBe("false");
    expect(screen.getByRole("button", { name: "ci" }).getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByRole("radio", { name: "features PROJECT" })).toBeDefined();
    expect(screen.queryByText("workflows")).toBeNull();
    // A folder with nothing inside does not open.
    expect(screen.queryByRole("button", { name: "docs" })).toBeNull();
    expect(screen.getByText("docs")).toBeDefined();

    // Act
    await act(async () => closed.click());

    // Assert
    expect(closed.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("workflows")).toBeDefined();
    expect(screen.getByText("acme/ci")).toBeDefined();
  });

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
    expect(document.body.textContent).toContain("Filled in from features/index.yaml.");
    expect(
      [...document.querySelectorAll(".add-fact")].map((f) => [
        f.querySelector("dt")?.textContent,
        f.querySelector("dd")?.textContent,
      ]),
    ).toEqual([
      ["Features", "5 files, 27 scenarios"],
      ["Parameters", "2 defined"],
      ["Custom types", "0 defined"],
      ["Values file", "values.yaml"],
    ]);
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
