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
const staging = decodePreset(await golden("project-preset.json"));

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

describe("TestProjectExecutions", () => {
  test.each<[string]>([
    ["only the project's executions are asked for, and a card has its commit and scope"],
  ])("%s", async () => {
    // Arrange
    const listExecutions = jest.fn(async (_q?: unknown) => listed(executions));

    // Act
    await open("executions", clientWith({ listExecutions }));

    // Assert
    expect(listExecutions).toHaveBeenCalledWith({ project: "ci" });
    expect(source().url).toBe("/api/v1/event");
    expect(screen.getAllByRole("article")).toHaveLength(7);
    expect(screen.getAllByText("Every scenario")).toHaveLength(7);
  });

  test.each<[string]>([["the retention sentence names the configuration's figures"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open("executions");

      // Assert
      await waitFor(() =>
        expect(document.querySelector(".project-retention")?.textContent).toBe(
          "7 executions kept. An execution is removed once 10 newer ones have finished, or 3 days after it finished. Set in Configuration. Executions started from the command line are not listed.",
        ),
      );
    },
  );

  test.each<[string]>([["no execution: told, no filter"]])("%s", async () => {
    // Arrange
    const client = clientWith({ listExecutions: async () => listed([]) });

    // Act
    await open("executions", client);

    // Assert
    expect(screen.getByText("No execution yet. Run ci to start one.")).toBeDefined();
    expect(screen.queryByLabelText("Filter executions")).toBeNull();
  });

  test.each<[string]>([["the filter narrows by name"]])("%s", async () => {
    // Arrange
    await open("executions");

    // Act
    fireEvent.change(screen.getByLabelText("Filter executions"), { target: { value: "nightly" } });

    // Assert
    expect(screen.getAllByRole("article").map((a) => a.querySelector("h2")?.textContent)).toEqual([
      "Nightly smoke",
    ]);
  });

  test.each<[string]>([["Retry on a finished execution opens the new execution from it"]])(
    "%s",
    async () => {
      // Arrange
      await open("executions");
      const card = screen.getByRole("article", { name: "Release 0.0.8" });

      // Act
      const retry = within(card).getByRole("link", {
        name: "Retry: open New execution with the scenarios, parameter values and concurrency of Release 0.0.8",
      });

      // Assert
      expect(retry.getAttribute("href")).toBe("/project/ci/run?from=01M8DWVHC0XHXYXY6YN04Z7NS4");
    },
  );

  test.each<[string]>([
    ["Report opens the dialog of a finished execution with the project's paths"],
  ])("%s", async () => {
    // Arrange
    await open("executions");
    const button = within(screen.getByRole("article", { name: "Release 0.0.8" })).getByRole(
      "button",
      {
        name: "Report",
      },
    );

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

  test.each<[string]>([["Remove asks the server and keeps the row until the stream says so"]])(
    "%s",
    async () => {
      // Arrange
      const deleteExecution = jest.fn(async (_id: string) => undefined);
      await open("executions", clientWith({ deleteExecution }));
      const button = within(screen.getByRole("article", { name: "Release 0.0.8" })).getByRole(
        "button",
        {
          name: "Remove",
        },
      );

      // Act
      await act(async () => button.click());

      // Assert
      expect(deleteExecution).toHaveBeenCalledWith("01M8DWVHC0XHXYXY6YN04Z7NS4");
      expect(screen.getByRole("article", { name: "Release 0.0.8" })).toBeDefined();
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
    expect(screen.getAllByRole("article")).toHaveLength(7);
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

describe("TestProjectParameters", () => {
  test.each<[string]>([["each parameter with its description, use and shared value"]])(
    "%s",
    async () => {
      // Arrange
      const withValue = [
        { ...(parameters[0] as (typeof parameters)[number]), value: "staging" },
        ...parameters.slice(1),
      ];

      // Act
      await open(
        "parameters",
        clientWith({ listProjectParameters: async () => listed(withValue) }),
      );
      await screen.findByRole("heading", { name: "Custom types" });

      // Assert
      const rows = [...document.querySelectorAll("tbody tr")].map((r) => r.textContent);
      expect(rows[0]).toStartWith("environmentWhere the release goes. Used in 3 scenarios.");
      expect(rows[1]).toStartWith("replicasUsed in 12 scenarios.");
      const environment = screen.getByLabelText("environment") as HTMLSelectElement;
      expect(environment.value).toBe("staging");
      expect([...environment.options].map((o) => o.text)).toEqual([
        "No shared value (default dev)",
        "dev",
        "staging",
        "prod",
      ]);
      expect((screen.getByLabelText("replicas") as HTMLInputElement).value).toBe("");
      expect(
        (screen.getByRole("button", { name: "Save shared values" }) as HTMLButtonElement).disabled,
      ).toBe(true);
    },
  );

  test.each<[string]>([
    ["changed values are saved as one patch, a cleared one as null, then read again"],
  ])("%s", async () => {
    // Arrange
    const withValue = [
      { ...(parameters[0] as (typeof parameters)[number]), value: "staging" },
      ...parameters.slice(1),
    ];
    const saveProjectValues = jest.fn(async () => {});
    const listProjectParameters = jest.fn(async () => listed(withValue));
    await open("parameters", clientWith({ saveProjectValues, listProjectParameters }));
    await screen.findByRole("heading", { name: "Custom types" });
    const reads = listProjectParameters.mock.calls.length;

    // Act
    fireEvent.change(screen.getByLabelText("environment"), { target: { value: "" } });
    fireEvent.change(screen.getByLabelText("replicas"), { target: { value: " 3 " } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Save shared values" }));
    });

    // Assert
    expect(saveProjectValues).toHaveBeenCalledWith("ci", { environment: null, replicas: "3" });
    await waitFor(() => expect(listProjectParameters).toHaveBeenCalledTimes(reads + 1));
  });

  test.each<[string]>([["a refused value is told beside its parameter"]])("%s", async () => {
    // Arrange
    const refused = new ApiError(
      400,
      decodeApiErrorBody({
        code: "INVALID_REQUEST",
        reason: "the values cannot be saved",
        detail: [{ field: "values.replicas", code: "INVALID_REQUEST", reason: "greater than 5" }],
      }),
    );
    await open(
      "parameters",
      clientWith({ saveProjectValues: async () => Promise.reject(refused) }),
    );
    await screen.findByRole("heading", { name: "Custom types" });

    // Act
    fireEvent.change(screen.getByLabelText("replicas"), { target: { value: "9" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Save shared values" }));
    });

    // Assert
    expect((await screen.findByRole("alert")).textContent).toBe("greater than 5");
    expect(screen.getByLabelText("replicas").getAttribute("aria-invalid")).toBe("true");
  });

  test.each<[string, "git" | "local", string]>([
    [
      "a Git project's values stay with the clone",
      "git",
      "kept with the clone, over the repository's values file",
    ],
    [
      "a local project's values go to its values file",
      "local",
      "written to the project's values file",
    ],
  ])("%s", async (_name, kind, lead) => {
    // Arrange
    const project = kind === "git" ? git : { ...local, name: "ci" };

    // Act
    await open("parameters", clientWith({ getProject: async () => project }));

    // Assert
    expect(await screen.findByText(new RegExp(lead.replace(/[.'()]/g, "\\$&")))).toBeDefined();
  });

  test.each<[string]>([["each custom type with its description, examples and schema"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open("parameters");
      await screen.findByRole("heading", { name: "Custom types" });

      // Assert
      const rows = [...document.querySelectorAll("tbody tr")].map((r) => r.textContent);
      expect(rows.slice(2)).toEqual([
        'versionA release number. Examples: 0.1.0.{"type":"string","pattern":"^[0-9]+\\\\.[0-9]+\\\\.[0-9]+$"}',
        'zone{"type":"string","enum":["eu","us"]}',
      ]);
    },
  );

  test.each<[string]>([["no custom type: told"]])("%s", async () => {
    // Arrange
    // Act
    await open("parameters", clientWith({ listProjectTypes: async () => listed([]) }));

    // Assert
    expect(await screen.findByText("This project's index defines no custom type.")).toBeDefined();
  });

  test.each<[string]>([["no parameter: told"]])("%s", async () => {
    // Arrange
    // Act
    await open("parameters", clientWith({ listProjectParameters: async () => listed([]) }));

    // Assert
    expect(await screen.findByText("No scenario of this project uses a parameter.")).toBeDefined();
  });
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
    expect(screen.getByText("Added").nextElementSibling?.textContent).toBe("2026-11-20");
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
      expect(screen.getByRole("button", { name: "Remove project" }).hasAttribute("disabled")).toBe(
        true,
      );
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
      const remove = screen.getByRole("button", { name: "Remove project" });
      expect(remove.hasAttribute("disabled")).toBe(true);

      // Act
      fireEvent.change(screen.getByLabelText(/^Type/), { target: { value: "ci" } });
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
      expect(document.body.textContent).toContain("files included");
    },
  );
});

describe("TestProjectPresets", () => {
  test.each<[string, string[]]>([
    [
      "each preset: its name, file, what it sets, the scenarios that use it and its tag",
      [
        "productionproduction.preset.jsonSets 1 parameterenvironmentUsed by 8 scenarios@sauron_preset_productionEdit the preset production",
        "stagingstaging.preset.yamlSets 2 parametersenvironmentrepositoryUrlUsed by 14 scenarios@sauron_preset_stagingEdit the preset staging",
      ],
    ],
  ])("%s", async (_, cards) => {
    // Arrange
    // Act
    await open("presets");
    const list = await screen.findByRole("list", { name: "Presets" });

    // Assert
    expect(
      within(list)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual(cards);
    expect(document.body.textContent).toContain(
      "2 presets. 5 of the 27 scenarios use none and run with the shared values. Changes are kept with the clone, over the repository's files.",
    );
  });

  test.each<[string]>([["a new preset: its name and the values filled in are created"]])(
    "%s",
    async () => {
      // Arrange
      const createPreset = jest.fn(async (..._: unknown[]) => staging);
      const listPresets = jest.fn(async () => listed(presets));
      await open("presets", clientWith({ createPreset, listPresets }));
      await screen.findByRole("list", { name: "Presets" });
      fireEvent.click(screen.getByRole("button", { name: "New preset" }));
      const dialog = within(screen.getByRole("dialog", { name: "New preset" }));

      // Act
      fireEvent.change(dialog.getByLabelText(/^Name/), { target: { value: "canary" } });
      fireEvent.change(dialog.getByLabelText("replicas"), { target: { value: " 2 " } });
      await act(async () => {
        fireEvent.click(dialog.getByRole("button", { name: "Save preset" }));
      });

      // Assert
      expect(createPreset).toHaveBeenCalledWith("ci", {
        name: "canary",
        values: { replicas: "2" },
      });
      await waitFor(() => expect(listPresets).toHaveBeenCalledTimes(2));
    },
  );

  test.each<[string]>([["an edit: renamed and its values replaced, the rename's cost told"]])(
    "%s",
    async () => {
      // Arrange
      const updatePreset = jest.fn(async (..._: unknown[]) => staging);
      await open("presets", clientWith({ updatePreset }));
      await screen.findByRole("list", { name: "Presets" });
      fireEvent.click(screen.getByRole("button", { name: "Edit the preset staging" }));
      const dialog = within(screen.getByRole("dialog", { name: "Edit preset staging" }));
      const hint = document.body.textContent;
      const presetOnly = dialog.queryByText("Preset only, not in the index");
      const resolved = dialog.queryByText("https://nexus.example/repo")?.parentElement?.textContent;

      // Act
      fireEvent.change(dialog.getByLabelText(/^Name/), { target: { value: "stage" } });
      fireEvent.change(dialog.getByLabelText("environment"), { target: { value: "" } });
      await act(async () => {
        fireEvent.click(dialog.getByRole("button", { name: "Save preset" }));
      });

      // Assert
      expect(hint).toContain(
        "Renaming it leaves the 14 scenarios that use the old tag without a preset.",
      );
      expect(presetOnly).not.toBeNull();
      expect(resolved).toBe("Resolves to https://nexus.example/repo");
      expect(updatePreset).toHaveBeenCalledWith("ci", "staging", {
        name: "stage",
        values: { repositoryUrl: "{{ .HTTP.Servers.nexus.URL }}/repo" },
      });
    },
  );

  test.each<[string, string, string]>([
    [
      "a preset-only value: its description, the fallback and what it resolves to",
      "repositoryUrl",
      "Preset only, not in the index Empty: no shared value. | Resolves to https://nexus.example/repo",
    ],
  ])("the edit dialog describes each value; %s", async (_, name, description) => {
    // Arrange
    await open("presets", clientWith({}));
    await screen.findByRole("list", { name: "Presets" });

    // Act
    fireEvent.click(screen.getByRole("button", { name: "Edit the preset staging" }));

    // Assert
    const dialog = within(screen.getByRole("dialog", { name: "Edit preset staging" }));
    const ids = (dialog.getByLabelText(name).getAttribute("aria-describedby") ?? "").split(" ");
    expect(ids.map((id) => document.getElementById(id)?.textContent).join(" | ")).toBe(description);
  });

  test.each<[string]>([["a taken name is told under the name"]])("%s", async () => {
    // Arrange
    const taken = new ApiError(
      409,
      decodeApiErrorBody({
        code: "PRESET_NAME_TAKEN",
        reason: "the preset cannot be created",
        detail: [
          { field: "name", code: "PRESET_NAME_TAKEN", reason: "a preset of this name exists" },
        ],
      }),
    );
    await open("presets", clientWith({ createPreset: async () => Promise.reject(taken) }));
    await screen.findByRole("list", { name: "Presets" });
    fireEvent.click(screen.getByRole("button", { name: "New preset" }));
    const dialog = within(screen.getByRole("dialog", { name: "New preset" }));

    // Act
    fireEvent.change(dialog.getByLabelText(/^Name/), { target: { value: "staging" } });
    await act(async () => {
      fireEvent.click(dialog.getByRole("button", { name: "Save preset" }));
    });

    // Assert
    expect(dialog.getByLabelText(/^Name/).getAttribute("aria-invalid")).toBe("true");
    expect(dialog.getByRole("alert").textContent).toBe("a preset of this name exists");
  });

  test.each<[string]>([["a remove in use: warned, then the file removed"]])("%s", async () => {
    // Arrange
    const removePreset = jest.fn(async () => {});
    await open("presets", clientWith({ removePreset }));
    await screen.findByRole("list", { name: "Presets" });
    fireEvent.click(screen.getByRole("button", { name: "Remove the preset staging" }));
    const dialog = within(screen.getByRole("dialog", { name: "Remove the preset staging?" }));
    const note = dialog.getByRole("note").textContent;

    // Act
    await act(async () => {
      fireEvent.click(dialog.getByRole("button", { name: "Remove preset" }));
    });

    // Assert
    expect(note).toBe(
      "14 scenarios are tagged @sauron_preset_staging. They run without a preset, and validation reports the tag.",
    );
    expect(removePreset).toHaveBeenCalledWith("ci", "staging");
  });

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
