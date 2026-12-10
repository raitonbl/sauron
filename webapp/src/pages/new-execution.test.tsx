import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { golden, listed } from "../../tests/live";
import { type ApiClient, ApiError } from "../api/client";
import { arr } from "../api/decode";
import {
  decodeApiErrorBody,
  decodeExecution,
  decodeFetchResult,
  decodeInfo,
  decodeProject,
  decodeProjectParameter,
  decodeValidation,
} from "../api/decoders";
import type { ExecutionCreate, Info, Validation } from "../api/types";
import { NewExecutionPage } from "./new-execution";

const info: Info = decodeInfo(await golden("info.json"));
const project = decodeProject(await golden("project.json"));
const executions = arr(decodeExecution)(await golden("execution-list.json"));
const created = decodeExecution(await golden("execution.json"));
const fetched = decodeFetchResult(await golden("project-fetch.json"));
const parameters = arr(decodeProjectParameter)(await golden("project-parameter-list.json"));
// The golden OK result lists a deselected file's problems as notices; this one has none.
const okValidation: Validation = {
  state: "OK",
  feature: decodeValidation(await golden("validation-ok.json")).feature?.map(
    ({ problem: _, ...f }) => f,
  ),
};
const COMMIT = fetched.commit ?? "";

// Two scenarios in one file and a second file with a problem, so a choice can be partial and a
// problem can be deselected.
const scoped: Validation = {
  state: "INVALID",
  feature: [
    {
      path: "release.feature",
      numberOfScenarios: 2,
      selected: true,
      scenario: [
        { name: "Bump", line: 3 },
        { name: "Tag", line: 8 },
      ],
    },
    {
      path: "approvals.feature",
      numberOfScenarios: 1,
      selected: true,
      scenario: [{ name: "Approve", line: 3 }],
      problem: [{ type: "UNDEFINED-STEP", line: 14, reason: "no sentence matches" }],
    },
  ],
};

// A finished execution of ci that ran one scenario of release.feature and one that is gone; its
// name is taken by itself.
const retried = {
  ...created,
  name: "Release candidate",
  project: "ci",
  state: "FAILED" as const,
  scenario: ["release.feature:Tag", "release.feature:Gone"],
  parameters: { environment: "staging", replicas: "3" },
  // Ran no preset: the golden's would claim environment's value.
  presetParameters: undefined,
};
const notFound = new ApiError(404, decodeApiErrorBody(await golden("error/NOT_FOUND.json")));

interface Fake {
  client: ApiClient;
  created: ExecutionCreate[];
  calls: string[];
}

function fakeClient(overrides: Partial<ApiClient> = {}, validation: Validation = scoped): Fake {
  const made: ExecutionCreate[] = [];
  const calls: string[] = [];
  const client = {
    getProject: async () => project,
    listExecutions: async () => listed(executions),
    fetchProject: async () => {
      calls.push("fetch");
      return fetched;
    },
    validate: async (body: unknown) => {
      calls.push(`validate ${JSON.stringify(body)}`);
      return validation;
    },
    listPresets: async () => listed([]),
    listProjectParameters: async (_name: string, query: unknown) => {
      calls.push(`parameters ${JSON.stringify(query)}`);
      return listed(parameters);
    },
    readProjectFile: async () =>
      Bun.file(`${import.meta.dir}/../../tests/empty.txt`)
        .text()
        .catch(() => ""),
    createExecution: async (body: ExecutionCreate) => {
      made.push(body);
      return created;
    },
    ...overrides,
  } as unknown as ApiClient;
  return { client, created: made, calls };
}

const button = (name: string): HTMLButtonElement =>
  screen.getByRole("button", { name, hidden: true });

// The sentence the locked Next is described by; none when Next is not locked.
function lockReason(): string | undefined {
  const next = button("Next");
  const id = next.getAttribute("aria-describedby");
  return next.getAttribute("aria-disabled") === "true" && id !== null
    ? (document.getElementById(id)?.textContent ?? undefined)
    : undefined;
}

function currentStep(): string {
  return document.querySelector('.wizard-steps [aria-current="step"]')?.textContent ?? "";
}

// Waits out the calls each click starts, which read fixture files and outlast one act.
async function click(name: string): Promise<void> {
  await act(async () => {
    button(name).click();
  });
  await waitFor(() =>
    expect(document.querySelector(".wizard")?.getAttribute("aria-busy")).toBe("false"),
  );
}

async function renderPage(client: ApiClient, from?: string): Promise<void> {
  await act(async () => {
    render(<NewExecutionPage client={client} info={info} name="ci" from={from} />);
  });
  await screen.findByLabelText("Search");
}

beforeEach(() => {
  window.history.replaceState(null, "", "/project/ci/run");
});

afterEach(cleanup);

describe("TestNewExecutionPage", () => {
  test.each<[string]>([["opening fetches the project and validates it at the commit that gave"]])(
    "%s",
    async () => {
      // Arrange
      const fake = fakeClient({}, okValidation);

      // Act
      await renderPage(fake.client);

      // Assert
      expect(fake.calls).toEqual(["fetch", `validate {"project":"ci","commit":"${COMMIT}"}`]);
      expect(currentStep()).toBe("1Scope");
      expect(document.body.textContent).toContain(`at ${COMMIT.slice(0, 7)}`);
      expect(screen.getByLabelText<HTMLInputElement>(/^Name/).value).toBe("ci");
    },
  );

  test.each<[string]>([["a name a kept execution has gets a suffix"]])("%s", async () => {
    // Arrange
    const taken = executions.map((e, i) => (i === 0 ? { ...e, name: "ci" } : e));
    const fake = fakeClient({ listExecutions: async () => listed(taken) });

    // Act
    await renderPage(fake.client);

    // Assert
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>(/^Name/).value).toBe("ci 2"),
    );
  });

  test.each<[string]>([
    ["a file with problems that is selected locks Next; deselecting it lets the run go"],
  ])("%s", async () => {
    // Arrange
    const fake = fakeClient();
    await renderPage(fake.client);
    const calls = fake.calls.length;

    // Act
    await click("Next");

    // Assert
    expect(currentStep()).toBe("1Scope (has problems)");
    expect(lockReason()).toBe("Fix or deselect approvals.feature to continue");
    expect(fake.calls).toHaveLength(calls);
    expect(document.querySelector(".wizard-count")).toBeNull();
    fireEvent.click(screen.getByLabelText("Every scenario of approvals.feature"));
    expect(lockReason()).toBeUndefined();
    expect(document.querySelector(".wizard-count")?.textContent).toBe("2 scenarios selected");
    await click("Next");
    expect(currentStep()).toBe("2Parameters");
    expect(fake.calls.at(-1)).toBe(
      `parameters {"commit":"${COMMIT}","scenario":["release.feature"]}`,
    );
  });

  test.each<[string]>([["a scenario deselected: the entry names the scenario"]])("%s", async () => {
    // Arrange
    const fake = fakeClient(
      {},
      { ...scoped, state: "OK", feature: [scoped.feature?.[0] as never] },
    );
    await renderPage(fake.client);
    fireEvent.click(screen.getByRole("button", { name: /^release.feature/ }));
    fireEvent.click(screen.getByLabelText("Bump"));

    // Act
    await click("Next");

    // Assert
    expect(fake.calls.at(-1)).toBe(
      `parameters {"commit":"${COMMIT}","scenario":["release.feature:Tag"]}`,
    );
  });

  test.each<[string]>([["nothing selected: Next is locked and says why"]])("%s", async () => {
    // Arrange
    const fake = fakeClient({}, okValidation);
    await renderPage(fake.client);
    const calls = fake.calls.length;

    // Act
    fireEvent.click(screen.getByRole("button", { name: "Select none" }));
    await click("Next");

    // Assert
    expect(lockReason()).toBe("Tick at least one scenario to continue");
    expect(currentStep()).toBe("1Scope");
    expect(fake.calls).toHaveLength(calls);
    expect(document.body.textContent).toContain("No scenario selected");
  });

  test.each<[string]>([["a Git project is fetched once, on opening: there is no Fetch again"]])(
    "%s",
    async () => {
      // Arrange
      const fake = fakeClient();

      // Act
      await renderPage(fake.client);

      // Assert
      expect(screen.queryByRole("button", { name: "Fetch again" })).toBeNull();
      expect(fake.calls.filter((c) => c === "fetch")).toHaveLength(1);
      expect(document.body.textContent).toContain("fetched when this page opened");
    },
  );

  test.each<[string]>([["Check again validates at the same commit without fetching"]])(
    "%s",
    async () => {
      // Arrange
      const fake = fakeClient();
      await renderPage(fake.client);

      // Act
      await click("Check again");

      // Assert
      expect(fake.calls.filter((c) => c === "fetch")).toHaveLength(1);
      expect(fake.calls).toHaveLength(3);
    },
  );

  test.each<{ name: string; kind: "git" | "local"; again: boolean }>([
    { name: "Check on a Git project reads no file again", kind: "git", again: false },
    { name: "Check on a local project reads the scenario read again", kind: "local", again: true },
  ])("$name", async ({ kind, again }) => {
    // Arrange
    let reads = 0;
    const fake = fakeClient({
      getProject: async () => ({ ...project, kind }),
      readProjectFile: async () => {
        reads++;
        return "";
      },
    });
    await renderPage(fake.client);
    // Opening reads no file: the validation gives each scenario's tags and lines.
    expect(reads).toBe(0);
    fireEvent.click(screen.getByRole("button", { name: /^release.feature/ }));
    await act(async () => button("Read the scenario: Bump").click());
    expect(reads).toBe(1);
    const before = reads;

    // Act
    await click("Check again");
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));

    // Assert
    expect(reads).toBe(again ? before * 2 : before);
  });

  test.each<[string]>([
    ["the whole run: name, scan, parameters, confirm, start with the commit and the selection"],
  ])("%s", async () => {
    // Arrange
    const fake = fakeClient({}, okValidation);
    await renderPage(fake.client);
    fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: "Release check" } });

    // Act
    await click("Next");
    expect(currentStep()).toBe("2Parameters");
    fireEvent.change(screen.getByLabelText(/^replicas/), { target: { value: "3" } });
    await click("Next");
    expect(currentStep()).toBe("3Confirm");
    expect(document.body.textContent).toContain("Scope");
    await act(async () => {
      button("Start").click();
    });

    // Assert
    await waitFor(() => expect(window.location.pathname).toBe(`/execution/${created.id}`));
    expect(fake.created).toEqual([
      {
        name: "Release check",
        project: "ci",
        commit: COMMIT,
        // environment's default is the server's to fill in: only a value typed is sent.
        parameters: { replicas: "3" },
        maximumConcurrency: 1,
      },
    ]);
  });

  test.each<[string]>([
    ["a retry: seeded from its source, a free name, the gone scenario told, then started"],
  ])("%s", async () => {
    // Arrange
    const fake = fakeClient({ getExecution: async () => ({ value: retried }) });
    await renderPage(fake.client, retried.id);
    await waitFor(() =>
      expect(screen.getByLabelText<HTMLInputElement>(/^Name/).value).toBe("Release candidate 2"),
    );

    // Act
    await click("Next");
    await click("Next");
    await act(async () => {
      button("Start").click();
    });

    // Assert
    await waitFor(() => expect(fake.created).toHaveLength(1));
    expect(fake.created[0]).toEqual({
      name: "Release candidate 2",
      project: "ci",
      commit: COMMIT,
      scenario: ["release.feature:Tag"],
      parameters: { environment: "staging", replicas: "3" },
      maximumConcurrency: retried.maximumConcurrency,
      description: retried.description,
    });
  });

  test.each<[string]>([["a retry shows its source, the proposed name and what was dropped"]])(
    "%s",
    async () => {
      // Arrange
      const fake = fakeClient({ getExecution: async () => ({ value: retried }) });

      // Act
      await renderPage(fake.client, retried.id);

      // Assert
      const note = screen.getByRole("note", { name: "Retry" });
      expect(note.textContent).toBe(
        "RETRYRetrying Release candidateIts selection, parameter values, concurrency and description are filled in. It runs on the current commit.",
      );
      expect(within(note).getByRole("link").getAttribute("href")).toBe(`/execution/${retried.id}`);
      await waitFor(() =>
        expect(document.body.textContent).toContain("Proposed: Release candidate is taken."),
      );
      expect(screen.getByLabelText<HTMLTextAreaElement>(/^Description/).value).toBe(
        retried.description ?? "",
      );
      expect(screen.getByRole("note", { name: "Dropped" }).textContent).toBe(
        "DROPPED1 scenario of Release candidate no longer exists and was dropped from the selection: release.feature, Gone.",
      );
      expect(
        screen.getByLabelText<HTMLInputElement>("Every scenario of approvals.feature").checked,
      ).toBe(false);
    },
  );

  test.each<[string]>([["a retry given its source's name: the refusal sits under the name"]])(
    "%s",
    async () => {
      // Arrange
      const refused = new ApiError(400, {
        code: "INVALID_REQUEST",
        reason: "the execution cannot be created",
        detail: [
          { field: "name", code: "EXECUTION_NAME_TAKEN", reason: "used by a live execution" },
        ],
      });
      const fake = fakeClient({
        getExecution: async () => ({ value: retried }),
        createExecution: async () => {
          throw refused;
        },
      });
      await renderPage(fake.client, retried.id);
      fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: retried.name } });
      await click("Next");
      await click("Next");

      // Act
      await act(async () => {
        button("Start").click();
      });

      // Assert
      await waitFor(() => expect(currentStep()).toBe("1Scope (has problems)"));
      expect(screen.getByLabelText(/^Name/).getAttribute("aria-invalid")).toBe("true");
      expect(document.body.textContent).toContain("used by a live execution");
    },
  );

  test.each<[string]>([["a retry of a pruned execution: the not-found page"]])("%s", async () => {
    // Arrange
    const fake = fakeClient({
      getExecution: async () => {
        throw notFound;
      },
    });

    // Act
    await act(async () => {
      render(<NewExecutionPage client={fake.client} info={info} name="ci" from="01GONE" />);
    });

    // Assert
    await screen.findByRole("heading", { name: "Page not found" });
    expect(fake.calls).toEqual([]);
  });

  test.each<[string]>([["a commit that changed: back to the scope, told to open it again"]])(
    "%s",
    async () => {
      // Arrange
      const changed = new ApiError(
        409,
        decodeApiErrorBody(await golden("error/COMMIT_CHANGED.json")),
      );
      const fake = fakeClient(
        {
          createExecution: async () => {
            throw changed;
          },
        },
        okValidation,
      );
      await renderPage(fake.client);
      await click("Next");
      fireEvent.change(screen.getByLabelText(/^replicas/), { target: { value: "3" } });
      await click("Next");

      // Act
      await act(async () => {
        button("Start").click();
      });

      // Assert
      await waitFor(() => expect(currentStep()).toBe("1Scope"));
      expect(screen.getByRole("alert").textContent).toContain("Open New execution again");
    },
  );

  test.each<[string]>([["a name an execution has: the refusal sits under the name"]])(
    "%s",
    async () => {
      // Arrange
      const refused = new ApiError(400, {
        code: "INVALID_REQUEST",
        reason: "the execution cannot be created",
        detail: [
          { field: "name", code: "EXECUTION_NAME_TAKEN", reason: "used by a kept execution" },
        ],
      });
      const fake = fakeClient(
        {
          createExecution: async () => {
            throw refused;
          },
        },
        okValidation,
      );
      await renderPage(fake.client);
      await click("Next");
      fireEvent.change(screen.getByLabelText(/^replicas/), { target: { value: "3" } });
      await click("Next");

      // Act
      await act(async () => {
        button("Start").click();
      });

      // Assert
      await waitFor(() => expect(currentStep()).toBe("1Scope (has problems)"));
      expect(document.body.textContent).toContain("used by a kept execution");
    },
  );

  test.each<[string]>([["the project fails to open: the reason and nothing to run"]])(
    "%s",
    async () => {
      // Arrange
      const failure = new ApiError(400, decodeApiErrorBody(await golden("error/GIT_FAILED.json")));
      const fake = fakeClient({
        fetchProject: async () => {
          throw failure;
        },
      });

      // Act
      await act(async () => {
        render(<NewExecutionPage client={fake.client} info={info} name="ci" />);
      });

      // Assert
      await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("git failed"));
      expect(button("Next").disabled).toBe(true);
      expect(button("Try again")).toBeDefined();
    },
  );

  test.each<[string]>([["Try again opens the project once more"]])("%s", async () => {
    // Arrange
    const failure = new ApiError(400, decodeApiErrorBody(await golden("error/GIT_FAILED.json")));
    let attempts = 0;
    const fake = fakeClient(
      {
        fetchProject: async () => {
          attempts++;
          if (attempts === 1) {
            throw failure;
          }
          return fetched;
        },
      },
      okValidation,
    );
    await act(async () => {
      render(<NewExecutionPage client={fake.client} info={info} name="ci" />);
    });
    await screen.findByRole("button", { name: "Try again" });

    // Act
    await click("Try again");

    // Assert
    expect(await screen.findByLabelText("Search")).toBeDefined();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  test.each<[string]>([["an unknown project: the reason"]])("%s", async () => {
    // Arrange
    const missing = new ApiError(404, decodeApiErrorBody(await golden("error/NOT_FOUND.json")));
    const fake = fakeClient({
      getProject: async () => {
        throw missing;
      },
    });

    // Act
    await act(async () => {
      render(<NewExecutionPage client={fake.client} info={info} name="nope" />);
    });

    // Assert
    expect((await screen.findByRole("status")).textContent).toContain("no execution has this id");
  });

  test.each<[string]>([["Cancel returns to the project; a choice made asks first when leaving"]])(
    "%s",
    async () => {
      // Arrange
      const fake = fakeClient({}, okValidation);
      await renderPage(fake.client);
      fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: "Mine" } });

      // Act
      act(() => button("Cancel").click());

      // Assert
      expect(document.querySelector("dialog")?.open).toBe(true);
      expect(window.location.pathname).toBe("/project/ci/run");
      act(() => button("Leave").click());
      expect(window.location.pathname).toBe("/project/ci");
    },
  );

  test.each<[string]>([["a project that has no commit: no Git line, no Fetch again"]])(
    "%s",
    async () => {
      // Arrange
      const local = { ...project, kind: "local" as const };
      const fake = fakeClient(
        { getProject: async () => local, fetchProject: async () => ({}) },
        okValidation,
      );

      // Act
      await renderPage(fake.client);

      // Assert
      expect(screen.queryByRole("button", { name: "Fetch again" })).toBeNull();
      expect(fake.calls.at(-1)).toBe('validate {"project":"ci"}');
    },
  );

  test.each<[string, "Cancel" | "Fetch and discard", string[], string]>([
    [
      "local preset files differ: Cancel leaves for the Presets tab, nothing fetched",
      "Cancel",
      [],
      "/project/ci/presets",
    ],
    [
      "local preset files differ: Fetch and discard opens the wizard, which fetches",
      "Fetch and discard",
      ["fetch"],
      "/project/ci/run",
    ],
  ])("%s", async (_, choice, fetches, path) => {
    // Arrange
    const fake = fakeClient({ getProject: async () => ({ ...project, presetsChanged: true }) });
    await act(async () => {
      render(<NewExecutionPage client={fake.client} info={info} name="ci" />);
    });
    const dialog = await screen.findByRole("dialog", {
      name: "Fetch and discard the local presets?",
    });

    // Act
    await act(async () => {
      within(dialog).getByRole("button", { name: choice }).click();
    });

    // Assert
    expect(fake.calls.filter((c) => c.startsWith("fetch"))).toEqual(fetches);
    expect(window.location.pathname).toBe(path);
  });
});

void jest;
