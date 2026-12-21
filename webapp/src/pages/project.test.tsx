import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { FakeSource, golden, listed, source } from "../../tests/live";
import { type ApiClient, ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeEntry,
  decodeExecution,
  decodeFetchResult,
  decodePreset,
  decodeProject,
  decodeProjectParameter,
  decodeProjectType,
  decodeValidation,
} from "../api/decoders";
import type { ProjectTab } from "../lib/route";
import { ProjectPage } from "./project";

const git = decodeProject(await golden("project.json"));
const local = {
  ...git,
  kind: "local" as const,
  name: "features",
  description: undefined,
  tags: [],
};
const executions = arr(decodeExecution)(await golden("execution-list.json")).map((e) => ({
  ...e,
  project: "ci",
}));
const configuration = arr(decodeEntry)(await golden("configuration.json"));
const parameters = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
const types = arr(decodeProjectType)(await golden("project-type-list.json"));
const validation = decodeValidation(await golden("validation-ok.json"));
const fetched = decodeFetchResult(await golden("project-fetch.json"));
const presets = arr(decodePreset)(await golden("project-preset-list.json"));

function clientWith(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    getProject: async () => git,
    listExecutions: async () => listed(executions),
    listConfiguration: async () => listed(configuration),
    listProjectParameters: async () => listed(parameters),
    listProjectTypes: async () => listed(types),
    listPresets: async () => listed(presets),
    fetchProject: async () => fetched,
    validate: async () => validation,
    readProjectFile: async () => "Feature: x\n",
    cancelExecution: () => new Promise(() => {}),
    ...overrides,
  } as unknown as ApiClient;
}

async function open(tab: ProjectTab, client: ApiClient = clientWith()): Promise<void> {
  await act(async () => {
    render(<ProjectPage client={client} name="ci" tab={tab} />);
  });
  await screen.findByRole("heading", { level: 1, name: "ci" });
}

const original = globalThis.EventSource;

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
  window.history.replaceState(null, "", "/project/ci");
});

afterEach(() => {
  cleanup();
  globalThis.EventSource = original;
});

describe("TestProjectPage", () => {
  test.each<[string]>([["the head: name, kind, description, tags, source and Run"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open("executions");

      // Assert
      expect(screen.getByText("GIT")).toBeDefined();
      expect(screen.getByText("CI pipelines of Acme")).toBeDefined();
      expect(screen.getByText("https://git.example/acme/ci.git · main · features")).toBeDefined();
      expect(screen.getByRole("link", { name: "Run" }).getAttribute("href")).toBe(
        "/project/ci/run",
      );
      expect(
        within(screen.getByRole("list", { name: "Tags" }))
          .getAllByRole("link")
          .map((l) => l.textContent),
      ).toEqual(["release", "smoke"]);
    },
  );

  test.each<[ProjectTab, string]>([
    ["executions", "Executions"],
    ["files", "Files"],
    ["parameters", "Parameters"],
    ["presets", "Presets"],
    ["settings", "Source"],
  ])("the %s tab is the page, the others link to theirs", async (tab, heading) => {
    // Arrange
    // Act
    await open(tab);

    // Assert
    const tabs = within(screen.getByRole("navigation", { name: "Project sections" }));
    expect(tabs.getAllByRole("link").map((l) => [l.textContent, l.getAttribute("href")])).toEqual([
      ["Executions", "/project/ci"],
      ["Files", "/project/ci/files"],
      ["Parameters", "/project/ci/parameters"],
      ["Presets", "/project/ci/presets"],
      ["Settings", "/project/ci/settings"],
    ]);
    expect(
      tabs.getAllByRole("link").filter((l) => l.getAttribute("aria-current") === "page"),
    ).toHaveLength(1);
    expect(await screen.findByRole("heading", { level: 2, name: heading })).toBeDefined();
  });

  test.each<[string]>([["an unknown project: the reason, no tabs"]])("%s", async () => {
    // Arrange
    const missing = new ApiError(404, decodeApiErrorBody(await golden("error/NOT_FOUND.json")));
    const client = clientWith({
      getProject: async () => {
        throw missing;
      },
    });

    // Act
    await act(async () => {
      render(<ProjectPage client={client} name="nope" tab="executions" />);
    });

    // Assert
    expect(
      await screen.findByRole("alert", { hidden: true }).catch(() => undefined),
    ).toBeUndefined();
    expect((await screen.findByRole("status")).textContent).toContain("no execution has this id");
    expect(screen.queryByRole("navigation", { name: "Project sections" })).toBeNull();
  });
});

// The row of the execution of that name, found by the link that opens it.
function rowOf(name: string): HTMLElement {
  const row = screen.getByRole("link", { name }).closest("tr");
  if (row === null) {
    throw new Error(`no row for ${name}`);
  }
  return row;
}

const shownNames = (): (string | null)[] =>
  [...document.querySelectorAll(".project-execution-name")].map((a) => a.textContent);

describe("TestProjectExecutions", () => {
  test.each<[string]>([
    ["only the project's executions are asked for, and a row has its status, scope and commit"],
  ])("%s", async () => {
    // Arrange
    const listExecutions = jest.fn(async (_q?: unknown) => listed(executions));

    // Act
    await open("executions", clientWith({ listExecutions }));

    // Assert
    expect(listExecutions).toHaveBeenCalledWith({ project: "ci" });
    expect(source().url).toBe("/api/v1/event");
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
      "Status",
      "Name",
      "Scope",
      "Commit",
      "Started",
      "Duration",
      "Result",
      "Actions",
    ]);
    expect(shownNames()).toHaveLength(7);
    const running = rowOf("Release candidate");
    expect(within(running).getByText("RUNNING")).toBeDefined();
    expect(within(running).getByText("All 5 files, 27 scenarios")).toBeDefined();
    expect(within(running).getByText("0123abc")).toBeDefined();
    expect(within(running).getByText("The release candidate, before the tag")).toBeDefined();
    expect(within(rowOf("Release 0.0.8")).getByText("PASSED")).toBeDefined();
    const counts = within(rowOf("Release 0.0.8")).getByRole("list", { name: "Scenario counts" });
    expect([...counts.querySelectorAll("li")].map((li) => li.textContent)).toEqual([
      "21 passed",
      "1 skipped",
    ]);
    expect(within(rowOf("Schedule review")).getByText("CANCELLED")).toBeDefined();
    expect(
      within(running).getByRole("link", { name: "Release candidate" }).getAttribute("href"),
    ).toBe("/execution/01M8GQ8E00DA5M3R0Q8XJ7HV9F");
    expect(document.body.textContent).toContain(
      "Newest first, with those sauron run -p started. A run of a folder or a Git repository keeps none.",
    );
  });

  test.each<[string]>([["the retention sentence counts the finished ones against the limit"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open("executions");

      // Assert
      await waitFor(() =>
        expect(document.querySelector(".project-retention")?.textContent).toBe(
          "3 of 10 kept. When an 11th finishes, the oldest is removed. Set in Configuration",
        ),
      );
    },
  );

  test.each<[string]>([["no execution: told in place of the table, no filter"]])("%s", async () => {
    // Arrange
    const client = clientWith({ listExecutions: async () => listed([]) });

    // Act
    await open("executions", client);

    // Assert
    expect(screen.getByText("No executions yet")).toBeDefined();
    expect(
      screen.getByText("Run this project to start its first one. Its history is kept here."),
    ).toBeDefined();
    expect(screen.queryByLabelText("Filter executions")).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();
  });

  test.each<[string, string, string[]]>([
    ["the filter narrows by name", "nightly", ["Nightly smoke"]],
    ["the filter narrows by the status shown", "cancelled", ["Schedule review"]],
    ["a filter nothing matches: told", "nope", []],
  ])("%s", async (_, query, names) => {
    // Arrange
    await open("executions");

    // Act
    fireEvent.change(screen.getByLabelText("Filter executions"), { target: { value: query } });

    // Assert
    expect(shownNames()).toEqual(names);
    expect(screen.queryByText("No execution matches.") !== null).toBe(names.length === 0);
  });

  test.each<[string, string, (string | RegExp)[]]>([
    [
      "one that runs: open and stop",
      "Release candidate",
      ["Open Release candidate", "Stop Release candidate"],
    ],
    ["one that is stopping: open only", "Hotfix 0.0.9", ["Open Hotfix 0.0.9"]],
    [
      "a finished one: open, report and remove, and no retry",
      "Release 0.0.8",
      ["Open Release 0.0.8", "Report of Release 0.0.8", /^Remove Release 0\.0\.8, .*\d\d:\d\d$/],
    ],
  ])("the actions of %s", async (_, name, labels) => {
    // Arrange
    // Act
    await open("executions");

    // Assert
    const actions = [...rowOf(name).querySelectorAll(".data-table-actions > *")].map((a) =>
      a.getAttribute("aria-label"),
    );
    expect(actions).toHaveLength(labels.length);
    for (const [i, label] of labels.entries()) {
      expect(actions[i]).toMatch(label);
    }
    expect(
      within(rowOf(name))
        .getByRole("link", { name: `Open ${name}` })
        .getAttribute("href"),
    ).toMatch(/^\/execution\//);
  });

  test.each<[string]>([
    ["Report opens the dialog of a finished execution with the project's paths"],
  ])("%s", async () => {
    // Arrange
    await open("executions");
    const button = screen.getByRole("button", { name: "Report of Release 0.0.8" });

    // Act
    await act(async () => button.click());

    // Assert
    expect(screen.getByLabelText<HTMLInputElement>("Report").value).toBe(
      "/home/dev/cli/reports/release-0.0.8",
    );
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>("Project").value).toContain(
        "git::https://git.example/acme/ci.git//features?ref=",
      ),
    );
  });

  test.each<[string, string, number]>([
    ["Cancel leaves the execution", "Cancel", 0],
    ["Remove execution asks the server", "Remove execution", 1],
  ])(
    "Remove asks first: %s, and the row stays until the stream says so",
    async (_, button, calls) => {
      // Arrange
      const deleteExecution = jest.fn(async (_id: string) => undefined);
      await open("executions", clientWith({ deleteExecution }));
      await act(async () =>
        screen.getByRole("button", { name: /^Remove Release 0\.0\.8/ }).click(),
      );
      const dialog = screen.getByRole("dialog", { name: /^Remove Release 0\.0\.8/, hidden: true });
      expect(
        within(dialog)
          .getAllByRole("listitem", { hidden: true })
          .map((li) => li.textContent),
      ).toEqual([
        "The execution leaves the history.",
        "Its report is deleted.",
        "The project and its other executions stay.",
      ]);
      expect(deleteExecution).not.toHaveBeenCalled();

      // Act
      await act(async () =>
        within(dialog).getByRole("button", { name: button, hidden: true }).click(),
      );

      // Assert
      expect(deleteExecution).toHaveBeenCalledTimes(calls);
      if (calls > 0) {
        expect(deleteExecution).toHaveBeenCalledWith("01M8DWVHC0XHXYXY6YN04Z7NS4");
      }
      expect(screen.queryByRole("dialog", { hidden: true })).toBeNull();
      expect(rowOf("Release 0.0.8")).toBeDefined();
    },
  );

  test.each<[string]>([["a remove the server refuses is told in the dialog, which stays"]])(
    "%s",
    async () => {
      // Arrange
      const refused = new ApiError(
        409,
        decodeApiErrorBody(await golden("error/NOT_FINISHED.json")),
      );
      const deleteExecution = async () => {
        throw refused;
      };
      await open("executions", clientWith({ deleteExecution }));
      await act(async () =>
        screen.getByRole("button", { name: /^Remove Release 0\.0\.8/ }).click(),
      );
      const dialog = screen.getByRole("dialog", { hidden: true });

      // Act
      await act(async () =>
        within(dialog).getByRole("button", { name: "Remove execution", hidden: true }).click(),
      );

      // Assert
      expect(within(dialog).getByRole("alert", { hidden: true }).textContent).toContain(
        refused.body.reason,
      );
    },
  );

  test.each<[string]>([["another project's create is not listed"]])("%s", async () => {
    // Arrange
    await open("executions");
    const envelope = (await golden("event/ExecutionCreateEvent.json")) as {
      event: { execution: Record<string, unknown> };
    };

    // Act
    await act(async () => {
      source().emit("ExecutionCreateEvent", {
        ...envelope,
        eventId: "01M8GP9999",
        event: { execution: { ...envelope.event.execution, id: "01OTHER", project: "billing" } },
      });
    });

    // Assert
    expect(shownNames()).toHaveLength(7);
  });
});

describe("TestProjectFiles", () => {
  test.each<[string]>([
    ["a Git project is fetched, then validated at the commit, and says where it is"],
  ])("%s", async () => {
    // Arrange
    const validate = jest.fn(async (_body: unknown) => validation);
    const fetchProject = jest.fn(async (_name: string) => fetched);

    // Act
    await open("files", clientWith({ validate, fetchProject }));
    await screen.findByLabelText("Filter files");

    // Assert
    expect(fetchProject).toHaveBeenCalledWith("ci");
    expect(validate).toHaveBeenCalledWith({ project: "ci", commit: fetched.commit });
    expect(document.body.textContent).toContain(`at ${fetched.commit?.slice(0, 7)}`);
    expect(screen.getByRole("button", { name: "Fetch again" })).toBeDefined();
  });

  test.each<[string]>([["the files: the index and the values first, each with what it is"]])(
    "%s",
    async () => {
      // Arrange
      const withIndex = {
        state: "OK" as const,
        feature: [
          { path: "approvals.feature", numberOfScenarios: 4, selected: true },
          { path: "values.yaml", numberOfScenarios: 0, selected: true },
          { path: "index.yaml", numberOfScenarios: 0, selected: true },
        ],
      };

      // Act
      await open("files", clientWith({ validate: async () => withIndex }));
      await screen.findByLabelText("Filter files");

      // Assert
      const items = [...document.querySelectorAll(".wizard-file")].map((b) => b.textContent);
      expect(items).toEqual([
        "index.yamlProject",
        "values.yamlShared values",
        "approvals.feature4 scenarios",
      ]);
    },
  );

  test.each<[string]>([["Fetch again fetches once more"]])("%s", async () => {
    // Arrange
    const fetchProject = jest.fn(async (_name: string) => fetched);
    await open("files", clientWith({ fetchProject }));
    await screen.findByLabelText("Filter files");

    // Act
    await act(async () => screen.getByRole("button", { name: "Fetch again" }).click());

    // Assert
    expect(fetchProject).toHaveBeenCalledTimes(2);
  });

  test.each<[string]>([["a local project has nothing to fetch again"]])("%s", async () => {
    // Arrange
    // Act
    await act(async () => {
      render(
        <ProjectPage
          client={clientWith({ getProject: async () => local, fetchProject: async () => ({}) })}
          name="features"
          tab="files"
        />,
      );
    });
    await screen.findByLabelText("Filter files");

    // Assert
    expect(screen.queryByRole("button", { name: "Fetch again" })).toBeNull();
  });

  test.each<[string]>([["a project that fails to open: the reason and Try again"]])(
    "%s",
    async () => {
      // Arrange
      const failure = new ApiError(400, decodeApiErrorBody(await golden("error/GIT_FAILED.json")));
      const fetchProject = jest
        .fn(async (_name: string) => fetched)
        .mockImplementationOnce(async () => {
          throw failure;
        });

      // Act
      await open("files", clientWith({ fetchProject }));

      // Assert
      expect((await screen.findByRole("status")).textContent).toContain("git failed");
      await act(async () => screen.getByRole("button", { name: "Try again" }).click());
      expect(await screen.findByLabelText("Filter files")).toBeDefined();
    },
  );
});

describe("TestProjectSettings", () => {
  test.each<[string]>([
    ["a Git project: its source, with the ref editable and the sub-path fixed"],
  ])("%s", async () => {
    // Arrange
    // Act
    await open("settings");

    // Assert
    expect(screen.getByLabelText<HTMLInputElement>("Ref").value).toBe("main");
    expect(document.body.textContent).toContain("https://git.example/acme/ci.git");
    expect(document.body.textContent).toContain("features");
    expect(screen.getByText("Added").nextElementSibling?.textContent).toMatch(
      /^2[01] Nov, \d\d:\d\d$/,
    );
    expect(screen.getByRole("button", { name: "Save ref" }).hasAttribute("disabled")).toBe(true);
  });

  test.each<[string]>([["Save ref sends the ref and reads the project again"]])("%s", async () => {
    // Arrange
    const updateProject = jest.fn(async (_n: string, _r: string) => git);
    const getProject = jest.fn(async () => git);
    await open("settings", clientWith({ updateProject, getProject }));
    fireEvent.change(screen.getByLabelText("Ref"), { target: { value: "release" } });
    const reads = getProject.mock.calls.length;

    // Act
    await act(async () => screen.getByRole("button", { name: "Save ref" }).click());

    // Assert
    expect(updateProject).toHaveBeenCalledWith("ci", "release");
    await waitFor(() => expect(getProject).toHaveBeenCalledTimes(reads + 1));
  });

  test.each<[string]>([["a ref git refuses: the reason, the ref kept"]])("%s", async () => {
    // Arrange
    const failure = new ApiError(400, decodeApiErrorBody(await golden("error/GIT_FAILED.json")));
    const updateProject = async () => {
      throw failure;
    };
    await open("settings", clientWith({ updateProject }));
    fireEvent.change(screen.getByLabelText("Ref"), { target: { value: "nope" } });

    // Act
    await act(async () => screen.getByRole("button", { name: "Save ref" }).click());

    // Assert
    expect(screen.getByRole("alert").textContent).toContain("git failed");
  });

  test.each<[string]>([["Remove is locked while an execution runs, and names it"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open("settings");

      // Assert
      expect(screen.getByLabelText(/^Type/).hasAttribute("disabled")).toBe(true);
      const remove = screen.getByRole("button", { name: "Remove project" });
      expect(remove.getAttribute("aria-disabled")).toBe("true");
      expect(
        document.getElementById(remove.getAttribute("aria-describedby") ?? "")?.textContent,
      ).toBe("Locked while 4 executions run");
      const running = screen.getByRole("status");
      expect(running.textContent).toContain("4 executions are still running");
      expect(
        within(running).getByRole("link", { name: "Release check" }).getAttribute("href"),
      ).toBe("/execution/01M8GP3TQRW088ZJQAN1ZWNZ86");
    },
  );

  test.each<[string]>([["Remove: the name typed unlocks it, and removing goes Home"]])(
    "%s",
    async () => {
      // Arrange
      const finished = executions.filter((e) => e.state === "COMPLETE");
      const removeProject = jest.fn(async (_n: string) => undefined);
      await open(
        "settings",
        clientWith({ listExecutions: async () => listed(finished), removeProject }),
      );
      const locked = screen.getByRole("button", { name: "Remove project" });
      expect(locked.getAttribute("aria-disabled")).toBe("true");
      expect(
        document.getElementById(locked.getAttribute("aria-describedby") ?? "")?.textContent,
      ).toBe("Type the project's name to unlock");
      await act(async () => locked.click());
      expect(removeProject).not.toHaveBeenCalled();

      // Act
      fireEvent.change(screen.getByLabelText(/^Type/), { target: { value: "ci" } });
      const remove = screen.getByRole("button", { name: "Remove project" });
      expect(remove.hasAttribute("aria-disabled")).toBe(false);
      await act(async () => remove.click());

      // Assert
      expect(removeProject).toHaveBeenCalledWith("ci");
      expect(window.location.pathname).toBe("/");
      expect(document.body.textContent).toContain("1 execution");
    },
  );

  test.each<[string]>([["Remove refused while running: the reason"]])("%s", async () => {
    // Arrange
    const failure = new ApiError(
      409,
      decodeApiErrorBody(await golden("error/PROJECT_RUNNING.json")),
    );
    const removeProject = async () => {
      throw failure;
    };
    await open("settings", clientWith({ listExecutions: async () => listed([]), removeProject }));
    fireEvent.change(screen.getByLabelText(/^Type/), { target: { value: "ci" } });

    // Act
    await act(async () => screen.getByRole("button", { name: "Remove project" }).click());

    // Assert
    expect(screen.getByRole("alert").textContent).toContain("an execution of the project runs");
    expect(window.location.pathname).toBe("/project/ci");
  });

  test.each<[string]>([["a local project: its folder, no ref, and the folder's files go with it"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await act(async () => {
        render(
          <ProjectPage
            client={clientWith({
              getProject: async () => local,
              listExecutions: async () => listed([]),
            })}
            name="features"
            tab="settings"
          />,
        );
      });
      await screen.findByRole("heading", { level: 1, name: "features" });

      // Assert
      expect(screen.queryByLabelText("Ref")).toBeNull();
      expect(screen.queryByText("Added")).toBeNull();
      expect(screen.getByText("Found").nextElementSibling?.textContent).toMatch(
        /^2[01] Nov, \d\d:\d\d$/,
      );
      expect(document.body.textContent).toContain(
        "Removing deletes the folder /home/dev/.sauron/projects/ci, files included, together with its 0 executions and their reports. There is no repository to add it back from.",
      );
      expect(document.body.textContent).not.toContain("A local project is removed the same way");
    },
  );
});

describe("TestProjectPresets", () => {
  test.each<[string, boolean, string[]]>([
    ["local preset files differ: the fetch waits for the user", true, []],
    ["they do not: the Files tab fetches", false, ["fetch"]],
  ])("%s", async (_, changed, fetches) => {
    // Arrange
    const calls: string[] = [];
    const client = clientWith({
      getProject: async () => ({ ...git, presetsChanged: changed }),
      fetchProject: async () => {
        calls.push("fetch");
        return fetched;
      },
    });

    // Act
    await open("files", client);
    await act(async () => {});

    // Assert
    expect(calls).toEqual(fetches);
    expect(
      screen.queryByRole("dialog", { name: "Fetch and discard the local presets?" }) !== null,
    ).toBe(changed);
  });

  test.each<[string]>([["Fetch and discard: the project is fetched"]])("%s", async () => {
    // Arrange
    const fetchProject = jest.fn(async () => fetched);
    await open(
      "files",
      clientWith({ getProject: async () => ({ ...git, presetsChanged: true }), fetchProject }),
    );
    const dialog = within(
      await screen.findByRole("dialog", { name: "Fetch and discard the local presets?" }),
    );

    // Act
    await act(async () => {
      fireEvent.click(dialog.getByRole("button", { name: "Fetch and discard" }));
    });

    // Assert
    await waitFor(() => expect(fetchProject).toHaveBeenCalledTimes(1));
  });
});
