import { afterEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { golden, listed } from "../../tests/live";
import { type ApiClient, ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeProject,
  decodeProjectParameter,
  decodeProjectType,
} from "../api/decoders";
import type { Project } from "../api/types";
import { ProjectParameters } from "./project-parameters";

const git = decodeProject(await golden("project.json"));
const local: Project = { ...git, kind: "local" };
const parameters = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
const types = arr(decodeProjectType)(await golden("project-type-list.json"));
const withValue = [
  {
    ...(parameters[0] as (typeof parameters)[number]),
    value: "staging",
    valueSource: "web" as const,
  },
  ...parameters.slice(1),
];

function clientWith(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    listProjectParameters: async () => listed(parameters),
    listProjectTypes: async () => listed(types),
    ...overrides,
  } as unknown as ApiClient;
}

// The tab, once its parameters and its types are read.
async function open(client: ApiClient = clientWith(), project: Project = git): Promise<void> {
  await act(async () => {
    render(<ProjectParameters client={client} project={project} />);
  });
  await waitFor(() => expect(screen.queryByText(/^Loading/)).toBeNull());
}

async function edit(): Promise<void> {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Edit values" }));
  });
}

const rows = (): (string | null)[] =>
  [...document.querySelectorAll("tbody tr")].map((r) => r.textContent);

afterEach(cleanup);

describe("TestProjectParameters", () => {
  test.each<[string, typeof parameters, string[]]>([
    [
      "at rest: each parameter, whether it is required, its use and the value a scenario reads",
      parameters,
      [
        "environmentWhere the release goes.Used in 3 scenarios.dev the default in index.yaml",
        "replicasRequired. Used in 12 scenarios.No shared value. Asked for at each execution.",
      ],
    ],
    [
      "a shared value saved in the web app",
      withValue,
      [
        "environmentWhere the release goes.Used in 3 scenarios.staging saved in the web app",
        "replicasRequired. Used in 12 scenarios.No shared value. Asked for at each execution.",
      ],
    ],
  ])("%s", async (_, items, want) => {
    // Arrange
    // Act
    await open(clientWith({ listProjectParameters: async () => listed(items) }));

    // Assert
    expect(rows()).toEqual(want);
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
      "Name",
      "Description",
      "Shared value",
    ]);
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Save values" })).toBeNull();
    expect(document.body.textContent).toContain(
      "Defined in index.yaml. Shared values come from values.yaml and fill in a new execution. Nothing here is a secret.",
    );
  });

  test.each<[string]>([["editing: an input per parameter, nothing to save yet"]])(
    "%s",
    async () => {
      // Arrange
      await open(clientWith({ listProjectParameters: async () => listed(withValue) }));

      // Act
      await edit();

      // Assert
      expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual([
        "Parameter",
        "Shared value",
      ]);
      expect(rows()[0]).toStartWith("environmentWhere the release goes.Used in 3 scenarios.");
      expect(rows()[1]).toStartWith("replicasRequired. Used in 12 scenarios.");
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
        (screen.getByRole("button", { name: "Save values" }) as HTMLButtonElement).disabled,
      ).toBe(true);
      expect(screen.queryByRole("button", { name: "Edit values" })).toBeNull();
      expect(screen.getByRole("link", { name: "Presets tab" }).getAttribute("href")).toBe(
        "/project/ci/presets",
      );
    },
  );

  test.each<[string]>([
    ["changed values are saved as one patch, a cleared one as null, then read again and told"],
  ])("%s", async () => {
    // Arrange
    const saveProjectValues = jest.fn(async () => {});
    const listProjectParameters = jest.fn(async () => listed(withValue));
    await open(clientWith({ saveProjectValues, listProjectParameters }));
    await edit();

    // Act
    fireEvent.change(screen.getByLabelText("environment"), { target: { value: "" } });
    fireEvent.change(screen.getByLabelText("replicas"), { target: { value: " 3 " } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Save values" }));
    });

    // Assert
    expect(saveProjectValues).toHaveBeenCalledWith("ci", { environment: null, replicas: "3" });
    await waitFor(() => expect(listProjectParameters).toHaveBeenCalledTimes(2));
    expect(screen.getByText("Shared values saved.")).toBeDefined();
    expect(await screen.findByRole("button", { name: "Edit values" })).toBeDefined();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  test.each<[string]>([["Discard changes leaves the values as they were, at rest"]])(
    "%s",
    async () => {
      // Arrange
      const saveProjectValues = jest.fn(async () => {});
      await open(clientWith({ saveProjectValues }));
      await edit();
      fireEvent.change(screen.getByLabelText("replicas"), { target: { value: "3" } });

      // Act
      fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));

      // Assert
      expect(saveProjectValues).not.toHaveBeenCalled();
      expect(screen.queryByRole("textbox")).toBeNull();
      expect(rows()[1]).toEndWith("No shared value. Asked for at each execution.");
    },
  );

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
    await open(clientWith({ saveProjectValues: async () => Promise.reject(refused) }));
    await edit();

    // Act
    fireEvent.change(screen.getByLabelText("replicas"), { target: { value: "9" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Save values" }));
    });

    // Assert
    expect((await screen.findByRole("alert")).textContent).toBe("greater than 5");
    expect(screen.getByLabelText("replicas").getAttribute("aria-invalid")).toBe("true");
    expect((screen.getByLabelText("replicas") as HTMLInputElement).value).toBe("9");
  });

  test.each<[string, Project, string]>([
    [
      "a Git project's values stay with the clone",
      git,
      "Values saved here are kept with the clone, over the repository's files.",
    ],
    [
      "a local project's values go to its values file",
      local,
      "Values saved here are written to the project's values file.",
    ],
  ])("%s", async (_, project, lead) => {
    // Arrange
    await open(clientWith(), project);

    // Act
    await edit();

    // Assert
    expect(document.body.textContent).toContain(lead);
  });

  test.each<[string]>([["each custom type: its name, description, examples and what a value is"]])(
    "%s",
    async () => {
      // Arrange
      // Act
      await open();

      // Assert
      const list = screen.getByRole("list", { name: "Custom types" });
      expect(
        within(list)
          .getAllByRole("listitem")
          .map((li) => li.textContent),
      ).toEqual([
        "{version}A release number. Examples: 0.1.0.^[0-9]+\\.[0-9]+\\.[0-9]+$",
        "{zone}euus",
      ]);
      expect(
        screen.getByRole("link", { name: "See them in Vocabulary" }).getAttribute("href"),
      ).toBe("/vocabulary/types");
    },
  );

  test.each<[string, Partial<ApiClient>, string, string]>([
    [
      "no custom type: told",
      { listProjectTypes: async () => listed([]) },
      "No custom types",
      "The project's index defines none. Its scenarios use the vocabulary's types.",
    ],
    [
      "no parameter: told, with nothing to edit",
      { listProjectParameters: async () => listed([]) },
      "No parameters",
      "The project's index declares no parameter, and no scenario reads one.",
    ],
  ])("%s", async (_, overrides, title, text) => {
    // Arrange
    // Act
    await open(clientWith(overrides));

    // Assert
    expect(screen.getByText(title).parentElement?.textContent).toBe(`${title}${text}`);
    expect(screen.queryByRole("button", { name: "Edit values" }) === null).toBe(
      title === "No parameters",
    );
  });
});
