import { afterEach, beforeAll, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { JSX } from "react";
import { apiError, FakeSource, golden, listed, source } from "../../tests/live";
import type { ApiClient, Listed } from "../api/client";
import { arr } from "../api/decode";
import { decodeExecution, decodeInfo, decodeProjectItem } from "../api/decoders";
import type { Execution, Info, ProjectItem } from "../api/types";
import { Home } from "./home";

async function executions(): Promise<Listed<Execution>> {
  return listed(arr(decodeExecution)(await golden("execution-list.json")));
}

async function projects(): Promise<Listed<ProjectItem>> {
  return listed(arr(decodeProjectItem)(await golden("project-list.json")));
}

function clientWith(overrides: Partial<ApiClient>): ApiClient {
  // Home calls only these.
  return {
    listProjects: projects,
    listExecutions: executions,
    cancelExecution: () => new Promise(() => {}),
    ...overrides,
  } as unknown as ApiClient;
}

let info: Info;

const home = (client: ApiClient, tag?: string): JSX.Element => (
  <Home client={client} info={info} tag={tag} />
);

const card = (name: string): HTMLElement => screen.getByRole("article", { name });
const buttons = (el: HTMLElement): string[] =>
  [...el.querySelectorAll("a, button")].map((e) => e.textContent ?? "");
const row = (name: string): HTMLElement => {
  const found = screen.getByRole("link", { name: `Open ${name}` }).closest("tr");
  if (found === null) {
    throw new Error(`no row for ${name}`);
  }
  return found;
};
const rowNames = (): (string | null | undefined)[] =>
  [...document.querySelectorAll("tbody tr")].map(
    (tr) => tr.querySelector(".project-name-link")?.textContent,
  );

const original = globalThis.EventSource;

beforeAll(async () => {
  info = decodeInfo(await golden("info.json"));
});

beforeEach(() => {
  FakeSource.last = undefined;
  globalThis.EventSource = FakeSource as unknown as typeof EventSource;
  window.history.replaceState(null, "", "/");
});

afterEach(() => {
  cleanup();
  jest.useRealTimers();
  globalThis.EventSource = original;
});

describe("TestHome", () => {
  test.each<[string]>([["the projects in their table, and the executions that run"]])(
    "%s",
    async () => {
      // Arrange
      const client = clientWith({});

      // Act
      render(home(client));

      // Assert
      expect(await screen.findByRole("heading", { name: "2 projects", level: 1 })).toBeDefined();
      expect(
        screen.getByText(
          "4 executions running now. Open a project to run it or to see its history.",
        ),
      ).toBeDefined();
      expect(source().url).toBe("/api/v1/event");
      const running = screen.getByRole("region", { name: "Running now" });
      expect(within(running).getAllByRole("article")).toHaveLength(4);
      expect(buttons(card("Release check"))).toContain("Stop");
      // CANCELLING is already stopping.
      expect(buttons(card("Hotfix 0.0.9"))).not.toContain("Stop");
      expect(buttons(card("Release check"))).not.toContain("Report");
      expect(buttons(card("Release check"))).not.toContain("Remove");
    },
  );

  test.each<[string, string[], string]>([
    [
      "features",
      ["LOCAL", "RUNNING", "Release check, running now", "6 executions"],
      "/project/features",
    ],
    ["ci", ["GIT", "RUNNING", "Release candidate, running now", "1 execution"], "/project/ci"],
  ])("the row of %s", async (name, texts, href) => {
    // Arrange
    render(home(clientWith({})));
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    const tr = row(name);

    // Assert
    for (const text of texts) {
      expect(tr.textContent).toContain(text);
    }
    expect(within(tr).getByRole("link", { name }).getAttribute("href")).toBe(href);
    expect(
      within(tr)
        .getByRole("link", { name: `Open ${name}` })
        .getAttribute("href"),
    ).toBe(href);
  });

  test.each<[string]>([["a Git project says its source"]])("%s", async () => {
    // Arrange
    render(home(clientWith({})));
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    const text = row("ci").textContent;

    // Assert
    expect(text).toContain("https://git.example/acme/ci.git · main · features");
    expect(text).toContain("CI pipelines of Acme");
  });

  test.each<[string]>([["a running row names its project and opens its execution"]])(
    "%s",
    async () => {
      // Arrange
      render(home(clientWith({})));
      await screen.findByRole("heading", { name: "2 projects" });

      // Act
      const running = within(screen.getByRole("region", { name: "Running now" })).getByRole(
        "article",
        { name: "Release check" },
      );

      // Assert
      expect(running.querySelector(".running-row-project")?.textContent).toBe("features");
      expect(within(running).getByRole("link", { name: "Open" }).getAttribute("href")).toBe(
        "/execution/01M8GP3TQRW088ZJQAN1ZWNZ86",
      );
      const counts = within(running).getByRole("list", { name: "Scenario counts" });
      expect([...counts.querySelectorAll("li")].map((li) => li.textContent)).toEqual([
        "11 passed",
        "2 failed",
        "1 errored",
        "1 cancelled",
        "1 skipped",
        "3 running",
        "8 pending",
      ]);
    },
  );

  test.each<[string, Execution[], ProjectItem[], string, string]>([
    [
      "nothing at all",
      [],
      [],
      "No projects yet",
      "Sauron lists every project in its home, and any you add from Git.",
    ],
  ])("%s", async (_, items, projectItems, heading, line) => {
    // Arrange
    const client = clientWith({
      listExecutions: async () => listed(items),
      listProjects: async () => listed(projectItems),
    });

    // Act
    render(home(client));

    // Assert
    expect(await screen.findByRole("heading", { name: heading })).toBeDefined();
    expect(screen.getByText(line)).toBeDefined();
    expect(screen.queryByRole("region", { name: "Running now" })).toBeNull();
    const projects = screen.getByRole("region", { name: "Projects" });
    expect(projects.textContent).toContain("Nothing to list");
    expect(projects.textContent).toContain(
      "Put a folder with an index file in /home/dev/.sauron, or add a project from a Git repository with the button above.",
    );
    expect(screen.queryByLabelText("Filter projects")).toBeNull();
    expect(screen.queryByRole("table")).toBeNull();
  });

  test.each<[string]>([["Add project leads to the page that adds one"]])("%s", async () => {
    // Arrange
    render(home(clientWith({})));

    // Act
    const link = await screen.findByRole("link", { name: "Add project" });

    // Assert
    expect(link.getAttribute("href")).toBe("/add-project");
  });
});

describe("TestHomeFilter", () => {
  test.each<[string, string, string | undefined, string[]]>([
    ["a name", "FEAT", undefined, ["features"]],
    ["a tag", "smoke", undefined, ["ci"]],
    ["a description is not searched", "acme", undefined, []],
    ["the tag of the address starts as the filter", "smoke", "smoke", ["ci"]],
  ])("%s", async (_, query, tag, names) => {
    // Arrange
    render(home(clientWith({}), tag));
    await screen.findByRole("heading", { name: "2 projects" });
    const box = screen.getByLabelText<HTMLInputElement>("Filter projects");
    expect(box.value).toBe(tag ?? "");

    // Act
    fireEvent.change(box, { target: { value: query } });

    // Assert
    expect(rowNames()).toEqual(names);
  });

  test.each<[string, string | undefined]>([
    ["nothing matches: the query is quoted, and Clear filter shows every project", undefined],
    ["nothing matches a tag of the address: Clear filter leaves the tag", "zzz"],
  ])("%s", async (_, tag) => {
    // Arrange
    window.history.replaceState(null, "", tag === undefined ? "/" : `/?tag=${tag}`);
    const { rerender } = render(home(clientWith({}), tag));
    await screen.findByRole("heading", { name: "2 projects" });
    fireEvent.change(screen.getByLabelText("Filter projects"), { target: { value: "zzz" } });
    const projects = screen.getByRole("region", { name: "Projects" });
    expect(projects.textContent).toContain('No project matches "zzz"');
    expect(projects.textContent).toContain(
      "Check the spelling, or clear the filter to see all 2 projects.",
    );
    expect(screen.queryByRole("table")).toBeNull();

    // Act
    act(() => screen.getByRole("button", { name: "Clear filter" }).click());
    // The address lost its tag; the application hands Home the new one.
    rerender(home(clientWith({})));

    // Assert
    expect(window.location.pathname + window.location.search).toBe("/");
    expect(screen.getByLabelText<HTMLInputElement>("Filter projects").value).toBe("");
    expect(rowNames()).toEqual(["ci", "features"]);
  });

  test.each<[string]>([["more than six projects are paged"]])("%s", async () => {
    // Arrange
    const [first] = (await projects()).items;
    if (first === undefined) {
      throw new Error("project-list.json is empty");
    }
    const many = Array.from({ length: 8 }, (_, i) => ({ ...first, name: `ci-${i}` }));
    render(home(clientWith({ listProjects: async () => listed(many) })));
    await screen.findByRole("heading", { name: "8 projects" });
    expect(rowNames()).toHaveLength(6);
    expect(screen.getByRole("navigation", { name: "Projects pages" }).textContent).toContain(
      "1 to 6 of 8",
    );

    // Act
    act(() => screen.getByRole("button", { name: "Next page" }).click());

    // Assert
    expect(rowNames()).toEqual(["ci-6", "ci-7"]);
  });

  test.each<[string]>([["a project's tag filters Home by it"]])("%s", async () => {
    // Arrange
    render(home(clientWith({})));
    const link = await screen.findByRole("link", { name: "smoke" });

    // Act
    act(() => link.click());

    // Assert
    expect(window.location.pathname + window.location.search).toBe("/?tag=smoke");
  });
});

describe("TestHomeLive", () => {
  test.each<[string]>([["ExecutionCreateEvent: the project's row has a new latest execution"]])(
    "%s",
    async () => {
      // Arrange
      render(home(clientWith({})));
      await screen.findByRole("heading", { name: "2 projects" });
      const envelope = (await golden("event/ExecutionCreateEvent.json")) as {
        event: { execution: Record<string, unknown> };
      };

      // Act
      await act(async () => {
        source().emit("ExecutionCreateEvent", {
          ...envelope,
          eventId: "01M8GP9999",
          event: {
            execution: {
              ...envelope.event.execution,
              id: "01M8GP9999NEW",
              name: "Fresh run",
              project: "features",
              creationDate: "2026-11-29T08:00:00Z",
            },
          },
        });
      });

      // Assert
      expect(row("features").textContent).toContain("Fresh run");
      expect(row("features").textContent).toContain("7 executions");
      expect(
        within(screen.getByRole("region", { name: "Running now" })).getAllByRole("article"),
      ).toHaveLength(5);
    },
  );

  test.each<[string]>([["ExecutionStateChangeEvent: a finished execution leaves Running now"]])(
    "%s",
    async () => {
      // Arrange
      render(home(clientWith({})));
      await screen.findByRole("heading", { name: "2 projects" });
      const envelope = (await golden("event/ExecutionStateChangeEvent.json")) as {
        event: { execution: Record<string, unknown> };
      };

      // Act
      await act(async () => {
        source().emit("ExecutionStateChangeEvent", {
          ...envelope,
          eventId: "01M8GP9999",
          event: {
            execution: {
              ...envelope.event.execution,
              id: "01M8GP3TQRW088ZJQAN1ZWNZ86",
              state: "FAILED",
              completionDate: "2026-11-28T09:20:00Z",
            },
          },
        });
      });

      // Assert
      expect(
        within(screen.getByRole("region", { name: "Running now" })).getAllByRole("article"),
      ).toHaveLength(3);
      expect(screen.getByText(/3 executions running now/)).toBeDefined();
    },
  );

  test.each<[string]>([["disconnected: the banner shows and clocks stop"]])("%s", async () => {
    // Arrange
    jest.useFakeTimers();
    const first = await executions();
    const firstProjects = await projects();
    const listExecutions = jest
      .fn(() => new Promise<Listed<Execution>>(() => {}))
      .mockImplementationOnce(async () => first);
    render(home(clientWith({ listExecutions, listProjects: async () => firstProjects })));
    await act(async () => {
      for (let i = 0; i < 10; i++) {
        await Promise.resolve();
      }
    });
    const clockOf = (): string =>
      card("Release check").querySelector(".running-row-clock")?.textContent ?? "";
    // Act
    act(() => source().fail());
    const before = clockOf();
    act(() => {
      jest.advanceTimersByTime(2000);
    });

    // Assert
    expect(screen.getByRole("status").textContent).toContain("Connection to Sauron lost");
    expect(clockOf()).toBe(before);
  });

  test.each<[string]>([["a failed load is retried: the banner says so"]])("%s", async () => {
    // Arrange
    const failure = await apiError(500, "INTERNAL");
    const client = clientWith({
      listProjects: async () => {
        throw failure;
      },
    });

    // Act
    render(home(client));

    // Assert
    expect((await screen.findByRole("status")).textContent).toContain(
      "Sauron is not answering; retrying.",
    );
  });
});

describe("TestHomeStop", () => {
  test.each<[string]>([["Stop opens the dialog and one click cancels"]])("%s", async () => {
    // Arrange
    const [cancelled] = (await executions()).items;
    if (cancelled === undefined) {
      throw new Error("execution-list.json is empty");
    }
    const cancelExecution = jest.fn(async (_id: string) => cancelled);
    render(home(clientWith({ cancelExecution })));
    const stop = within(await screen.findByRole("article", { name: "Release check" })).getByRole(
      "button",
      { name: "Stop" },
    );
    act(() => stop.click());

    // Act
    await act(async () => {
      within(document.querySelector("dialog") as HTMLElement)
        .getByRole("button", { name: "Stop", hidden: true })
        .click();
    });

    // Assert
    expect(cancelExecution).toHaveBeenCalledWith("01M8GP3TQRW088ZJQAN1ZWNZ86");
    expect(document.querySelector("dialog")).toBeNull();
  });
});
