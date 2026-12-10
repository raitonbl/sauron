import { afterEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { apiError, golden, listed } from "../../tests/live";
import { type ApiClient, ApiError, type Listed } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodePreset,
  decodePresetScenario,
  decodeProject,
  decodeProjectParameter,
} from "../api/decoders";
import type { Preset, Project } from "../api/types";
import { ProjectPresets } from "./project-presets";

const git = decodeProject(await golden("project.json"));
const local: Project = { ...git, kind: "local" };
const parameters = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
const presets = arr(decodePreset)(await golden("project-preset-list.json"));
const staging = decodePreset(await golden("project-preset.json"));
const scenarios = arr(decodePresetScenario)(await golden("project-preset-scenario-list.json"));
// As the server answers a whole project: its presets, and its scenarios in X-Scenario-Count.
const counted = (items: Preset[]): Listed<Preset> => ({ ...listed(items), scenarioCount: 27 });
// 23 presets, the golden one under other names.
const many = Array.from({ length: 23 }, (_, i) => ({
  ...staging,
  name: `p${String(i + 1).padStart(2, "0")}`,
}));

function clientWith(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    listPresets: async () => counted(presets),
    listProjectParameters: async () => listed(parameters),
    listPresetScenarios: async () => ({ ...listed(scenarios), totalCount: 14 }),
    ...overrides,
  } as unknown as ApiClient;
}

// The tab, once its presets are read.
async function open(client: ApiClient = clientWith(), project: Project = git): Promise<void> {
  await act(async () => {
    render(<ProjectPresets client={client} project={project} />);
  });
  await waitFor(() => expect(screen.queryByText(/^Loading/)).toBeNull());
}

const names = (): (string | null | undefined)[] =>
  within(screen.getByRole("list", { name: "Presets" }))
    .getAllByRole("heading", { level: 3 })
    .map((h) => h.textContent);

afterEach(cleanup);

describe("TestProjectPresets", () => {
  test.each<[string, Listed<Preset>, Project, string]>([
    [
      "each preset: its name, file, what it sets, the scenarios that use it and its tag",
      counted(presets),
      git,
      "2 presets. 5 of the 27 scenarios use none and run with the shared values. Changes are kept with the clone, over the repository's files.",
    ],
    [
      "no scenario total: the footer leaves the sentence out",
      listed(presets),
      git,
      "2 presets. Changes are kept with the clone, over the repository's files.",
    ],
    [
      "a local project: changes go to its folder",
      listed(presets),
      local,
      "2 presets. Changes are written to the project's folder.",
    ],
  ])("%s", async (_, answer, project, foot) => {
    // Arrange
    // Act
    await open(clientWith({ listPresets: async () => answer }), project);

    // Assert
    expect(
      within(screen.getByRole("list", { name: "Presets" }))
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual([
      "productionproduction.preset.jsonSets 1 parameterenvironmentUsed by 8 scenarios@sauron_preset_productionEdit the preset production",
      "stagingstaging.preset.yamlSets 2 parametersenvironmentrepositoryUrlUsed by 14 scenarios@sauron_preset_stagingEdit the preset staging",
    ]);
    expect(document.querySelector(".presets-foot")?.textContent).toBe(foot);
    expect(screen.queryByLabelText("Filter presets")).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Presets pages" })).toBeNull();
  });

  test.each<[string]>([["no preset: said in place of the list, with how to add one"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open(clientWith({ listPresets: async () => counted([]) }));

      // Assert
      expect(screen.getByText("No presets").parentElement?.textContent).toBe(
        "No presetsEvery scenario runs with the shared values. Add a preset to give some scenarios other values.",
      );
      expect(screen.queryByRole("list", { name: "Presets" })).toBeNull();
      expect(document.querySelector(".presets-foot")).toBeNull();
      expect(screen.getByRole("button", { name: "New preset" })).toBeDefined();
    },
  );

  test.each<[string, string, boolean, string[], string, string | undefined]>([
    [
      "many presets: the first eight, and the pages",
      "",
      false,
      ["p01", "p02", "p03", "p04", "p05", "p06", "p07", "p08"],
      "23 presets. Changes are kept with the clone, over the repository's files.",
      "1 to 8 of 23",
    ],
    [
      "the next page",
      "",
      true,
      ["p09", "p10", "p11", "p12", "p13", "p14", "p15", "p16"],
      "23 presets. Changes are kept with the clone, over the repository's files.",
      "9 to 16 of 23",
    ],
    [
      "filtered by name: the matches, on one page",
      "p2",
      false,
      ["p20", "p21", "p22", "p23"],
      "4 of the 23 presets shown. Changes are kept with the clone, over the repository's files.",
      undefined,
    ],
    [
      "filtered by a parameter every preset sets: all of them",
      "repositoryurl",
      false,
      ["p01", "p02", "p03", "p04", "p05", "p06", "p07", "p08"],
      "23 presets. Changes are kept with the clone, over the repository's files.",
      "1 to 8 of 23",
    ],
  ])("%s", async (_, query, next, shown, foot, range) => {
    // Arrange
    await open(clientWith({ listPresets: async () => counted(many) }));

    // Act
    fireEvent.change(screen.getByLabelText("Filter presets"), { target: { value: query } });
    if (next) {
      fireEvent.click(screen.getByRole("button", { name: "Next page" }));
    }

    // Assert
    expect(names()).toEqual(shown);
    expect(document.querySelector(".presets-foot-text")?.textContent).toBe(foot);
    expect(document.querySelector(".pager-range")?.textContent).toBe(range);
  });

  test.each<[string]>([["a filter nothing matches says so"]])("%s", async () => {
    // Arrange
    await open(clientWith({ listPresets: async () => counted(many) }));

    // Act
    fireEvent.change(screen.getByLabelText("Filter presets"), { target: { value: "canary" } });

    // Assert
    expect(screen.queryByRole("list", { name: "Presets" })).toBeNull();
    expect(screen.getByText('No preset has "canary" in its name or its parameters.')).toBeDefined();
  });

  test.each<[string]>([["past two parameters: one chip holds the rest, and shows them"]])(
    "%s",
    async () => {
      // Arrange
      const three = {
        ...staging,
        parameters: [
          ...staging.parameters,
          { name: "zone", value: "eu", resolvedValue: "eu" },
          { name: "tier", value: "1", resolvedValue: "1" },
        ],
      };
      await open(clientWith({ listPresets: async () => counted([three]) }));
      const more = screen.getByRole("button", { name: "+2 more parameters: zone, tier" });
      const before = screen.queryByText("zone", { selector: ".tag" });

      // Act
      fireEvent.click(more);

      // Assert
      expect(before).toBeNull();
      expect(
        [...document.querySelectorAll(".presets-item .tag")].map((t) => t.textContent),
      ).toEqual(["environment", "repositoryUrl", "zone", "tier"]);
    },
  );

  test.each<[string]>([["a new preset: created, read again, and told at the top of the list"]])(
    "%s",
    async () => {
      // Arrange
      const createPreset = jest.fn(async (..._: unknown[]) => ({ ...staging, name: "canary" }));
      const listPresets = jest.fn(async () => counted(presets));
      await open(clientWith({ createPreset, listPresets }));
      fireEvent.click(screen.getByRole("button", { name: "New preset" }));
      const dialog = within(screen.getByRole("dialog", { name: "New preset" }));
      const hint = document.getElementById(
        (dialog.getByLabelText(/^Name/).getAttribute("aria-describedby") ?? "").trim(),
      )?.textContent;

      // Act
      fireEvent.change(dialog.getByLabelText(/^Name/), { target: { value: "canary" } });
      fireEvent.change(dialog.getByLabelText("replicas"), { target: { value: " 2 " } });
      await act(async () => {
        fireEvent.click(dialog.getByRole("button", { name: "Save preset" }));
      });

      // Assert
      expect(hint).toBe(
        "The name becomes the file <name>.preset.yaml and the tag @sauron_preset_<name>. It cannot be one the project already has.",
      );
      expect(createPreset).toHaveBeenCalledWith("ci", {
        name: "canary",
        values: { replicas: "2" },
      });
      await waitFor(() => expect(listPresets).toHaveBeenCalledTimes(2));
      expect(screen.queryByRole("dialog")).toBeNull();
      const banner = screen.getByText("canary").closest('[role="status"]');
      expect(banner?.textContent).toBe("Preset canary saved.");

      // Act
      fireEvent.click(within(banner as HTMLElement).getByRole("button", { name: "Dismiss" }));

      // Assert
      expect(screen.queryByText("canary")).toBeNull();
    },
  );

  test.each<[string, string, string, string]>([
    [
      "a name the rule refuses: the rule and a name that follows it",
      "Staging EU",
      "A name uses lower-case letters, digits, dashes and underscores. Try staging-eu.",
      "Fix the name to save.",
    ],
    [
      "a name the project has",
      "staging",
      "The project already has a preset named staging. Give this one another name.",
      "Fix the name to save.",
    ],
    ["no name yet: nothing wrong, nothing to save", " ", "", "Give the preset a name."],
  ])("while typing, %s; Save preset is locked", async (_, name, problem, reason) => {
    // Arrange
    const createPreset = jest.fn(async () => staging);
    await open(clientWith({ createPreset }));
    fireEvent.click(screen.getByRole("button", { name: "New preset" }));
    const dialog = within(screen.getByRole("dialog", { name: "New preset" }));

    // Act
    fireEvent.change(dialog.getByLabelText(/^Name/), { target: { value: name } });
    const save = dialog.getByRole("button", { name: "Save preset" });
    fireEvent.click(save);

    // Assert
    expect(dialog.queryByRole("alert")?.textContent ?? "").toBe(problem);
    expect(dialog.getByLabelText(/^Name/).getAttribute("aria-invalid")).toBe(
      problem === "" ? null : "true",
    );
    expect(save.getAttribute("aria-disabled")).toBe("true");
    expect(document.getElementById(save.getAttribute("aria-describedby") ?? "")?.textContent).toBe(
      reason,
    );
    expect(createPreset).not.toHaveBeenCalled();
  });

  test.each<[string]>([["an edit: renamed and its values replaced, the rename's cost told"]])(
    "%s",
    async () => {
      // Arrange
      const updatePreset = jest.fn(async (..._: unknown[]) => staging);
      await open(clientWith({ updatePreset }));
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
        "Saved as staging.preset.yaml. Scenarios pick it with @sauron_preset_staging. Renaming it leaves the 14 scenarios that use the old tag without a preset.",
      );
      expect(presetOnly).not.toBeNull();
      expect(resolved).toBe("Resolves to https://nexus.example/repo");
      expect(updatePreset).toHaveBeenCalledWith("ci", "staging", {
        name: "stage",
        values: { repositoryUrl: "{{ .HTTP.Servers.nexus.URL }}/repo" },
      });
    },
  );

  test.each<[string, string, string, string]>([
    [
      "a preset-only value: its description, the fallback and what it resolves to",
      "repositoryUrl",
      "Preset only, not in the index Empty: no shared value. | Resolves to https://nexus.example/repo",
      "Not set",
    ],
    [
      "an index parameter with no shared value",
      "replicas",
      " Empty: no shared value.",
      "Not set: no shared value",
    ],
  ])("the edit panel describes each value; %s", async (_, name, description, placeholder) => {
    // Arrange
    await open();

    // Act
    fireEvent.click(screen.getByRole("button", { name: "Edit the preset staging" }));

    // Assert
    const dialog = within(screen.getByRole("dialog", { name: "Edit preset staging" }));
    const input = dialog.getByLabelText(name);
    const ids = (input.getAttribute("aria-describedby") ?? "").split(" ");
    expect(ids.map((id) => document.getElementById(id)?.textContent).join(" | ")).toBe(description);
    expect(input.getAttribute("placeholder")).toBe(placeholder);
  });

  test.each<[string]>([["Add a parameter asks its name, then gives it a row"]])("%s", async () => {
    // Arrange
    await open();
    fireEvent.click(screen.getByRole("button", { name: "New preset" }));
    const dialog = within(screen.getByRole("dialog", { name: "New preset" }));
    const asked = dialog.queryByLabelText("Parameter to add");

    // Act
    fireEvent.click(dialog.getByRole("button", { name: "Add a parameter" }));
    fireEvent.change(dialog.getByLabelText("Parameter to add"), { target: { value: " region " } });
    fireEvent.click(dialog.getByRole("button", { name: "Add" }));

    // Assert
    expect(asked).toBeNull();
    expect(dialog.getByLabelText("region").getAttribute("placeholder")).toBe("Not set");
    expect(dialog.queryByLabelText("Parameter to add")).toBeNull();
    expect(dialog.getByRole("button", { name: "Add a parameter" })).toBeDefined();
  });

  test.each<[string]>([["a name the server refuses is told under the name"]])("%s", async () => {
    // Arrange
    // The server names the field; the golden body is the error without its detail.
    const taken = new ApiError(
      409,
      decodeApiErrorBody({
        ...((await golden("error/PRESET_NAME_TAKEN.json")) as object),
        detail: [
          { field: "name", code: "PRESET_NAME_TAKEN", reason: "a preset of this name exists" },
        ],
      }),
    );
    await open(clientWith({ createPreset: async () => Promise.reject(taken) }));
    fireEvent.click(screen.getByRole("button", { name: "New preset" }));
    const dialog = within(screen.getByRole("dialog", { name: "New preset" }));

    // Act
    fireEvent.change(dialog.getByLabelText(/^Name/), { target: { value: "canary" } });
    await act(async () => {
      fireEvent.click(dialog.getByRole("button", { name: "Save preset" }));
    });

    // Assert
    expect(dialog.getByLabelText(/^Name/).getAttribute("aria-invalid")).toBe("true");
    expect(dialog.getByRole("alert").textContent).toBe("a preset of this name exists");
  });

  test.each<[string]>([["a save that fails: the panel stays, the changes with it"]])(
    "%s",
    async () => {
      // Arrange
      const failed = await apiError(500, "INTERNAL");
      await open(clientWith({ updatePreset: async () => Promise.reject(failed) }));
      fireEvent.click(screen.getByRole("button", { name: "Edit the preset staging" }));
      const dialog = within(screen.getByRole("dialog", { name: "Edit preset staging" }));
      fireEvent.change(dialog.getByLabelText("replicas"), { target: { value: "4" } });

      // Act
      await act(async () => {
        fireEvent.click(dialog.getByRole("button", { name: "Save preset" }));
      });

      // Assert
      expect(dialog.getByRole("alert").textContent).toBe(
        `FAILEDCould not save staging.preset.yaml: ${(failed.body.message ?? failed.body.reason).replace(/\.$/, "")}. Your changes are still here. Fix what stops the save, then save again.`,
      );
      expect((dialog.getByLabelText("replicas") as HTMLInputElement).value).toBe("4");
    },
  );

  test.each<[string, Partial<ApiClient>, string, string[]]>([
    [
      "its scenarios, counted by the server and the first named",
      {},
      "14 scenarios use it through @sauron_preset_staging. They will run with the shared values until the tag is taken off or the preset is added again.",
      ["deploy.feature:12 Deploy to staging", "release/tag.feature:4 Tag a release", "and 12 more"],
    ],
    [
      "one scenario",
      { listPresetScenarios: async () => listed(scenarios.slice(0, 1)) },
      "1 scenario uses it through @sauron_preset_staging. It will run with the shared values until the tag is taken off or the preset is added again.",
      ["deploy.feature:12 Deploy to staging"],
    ],
    [
      "scenarios that cannot be read: the preset's own count",
      { listPresetScenarios: async () => Promise.reject(new Error("offline")) },
      "14 scenarios use it through @sauron_preset_staging. They will run with the shared values until the tag is taken off or the preset is added again.",
      [],
    ],
  ])("a remove says what loses the preset: %s", async (_, overrides, warning, named) => {
    // Arrange
    const removePreset = jest.fn(async () => {});
    const listPresetScenarios = jest.fn(
      overrides.listPresetScenarios ?? (async () => ({ ...listed(scenarios), totalCount: 14 })),
    );
    await open(clientWith({ removePreset, listPresetScenarios }));
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Remove the preset staging" }));
    });
    const dialog = within(screen.getByRole("dialog", { name: /^Remove preset staging/ }));
    const status = dialog.getByRole("status");
    const told = status.querySelector("p")?.textContent;
    const scenariosNamed = within(status)
      .queryAllByRole("listitem")
      .map((li) => li.textContent);
    const body = screen.getByRole("dialog").textContent;

    // Act
    await act(async () => {
      fireEvent.click(dialog.getByRole("button", { name: "Remove preset" }));
    });

    // Assert
    expect(listPresetScenarios).toHaveBeenCalledWith("ci", "staging", 5);
    expect(body).toContain("staging.preset.yaml is removed from the project.");
    expect(told).toBe(warning);
    expect(scenariosNamed).toEqual(named);
    expect(removePreset).toHaveBeenCalledWith("ci", "staging");
    expect(
      screen.getByText("staging", { selector: '[role="status"] *' }).parentElement?.textContent,
    ).toBe("Preset staging removed.");
  });

  test.each<[string]>([["a preset no scenario uses is removed with no warning"]])(
    "%s",
    async () => {
      // Arrange
      const unused = { ...staging, numberOfScenarios: 0 };
      await open(
        clientWith({
          listPresets: async () => counted([unused]),
          listPresetScenarios: async () => listed([]),
        }),
      );

      // Act
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "Remove the preset staging" }));
      });

      // Assert
      const dialog = within(screen.getByRole("dialog", { name: /^Remove preset staging/ }));
      expect(dialog.queryByRole("status")).toBeNull();
    },
  );
});
