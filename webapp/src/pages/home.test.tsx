import { afterEach, beforeEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { apiError, FakeSource, golden, listed, source } from "../../tests/live";
import type { ApiClient, Listed } from "../api/client";
import { arr } from "../api/decode";
import { decodeExecution, decodeProjectItem } from "../api/decoders";
import type { Execution, ProjectItem } from "../api/types";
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

const card = (name: string): HTMLElement => screen.getByRole("article", { name });
const buttons = (el: HTMLElement): string[] =>
  [...el.querySelectorAll("a, button")].map((e) => e.textContent ?? "");

const original = globalThis.EventSource;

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
  test.each<[string]>([["the projects with their cards, and the executions that run"]])(
    "%s",
    async () => {
      // Arrange
      const client = clientWith({});

      // Act
      render(<Home client={client} />);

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
  ])("the card of %s", async (name, texts, href) => {
    // Arrange
    render(<Home client={clientWith({})} />);
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    const article = screen.getByRole("article", { name });

    // Assert
    for (const text of texts) {
      expect(article.textContent).toContain(text);
    }
    expect(within(article).getByRole("link", { name: "Open" }).getAttribute("href")).toBe(href);
  });

  test.each<[string]>([["a Git project says its source"]])("%s", async () => {
    // Arrange
    render(<Home client={clientWith({})} />);
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    const text = card("ci").textContent;

    // Assert
    expect(text).toContain("https://git.example/acme/ci.git · main · features");
    expect(text).toContain("CI pipelines of Acme");
  });

  test.each<[string]>([["a running card names its project and links it"]])("%s", async () => {
    // Arrange
    render(<Home client={clientWith({})} />);
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    const link = within(
      within(screen.getByRole("region", { name: "Running now" })).getByRole("article", {
        name: "Release check",
      }),
    ).getByRole("link", { name: "features" });

    // Assert
    expect(link.getAttribute("href")).toBe("/project/features");
  });

  test.each<[string, Execution[], ProjectItem[], string, string]>([
    [
      "nothing at all",
      [],
      [],
      "No projects",
      "Add a Git project, or put a folder with an index file in Sauron's home.",
    ],
  ])("%s", async (_, items, projectItems, heading, line) => {
    // Arrange
    const client = clientWith({
      listExecutions: async () => listed(items),
      listProjects: async () => listed(projectItems),
    });

    // Act
    render(<Home client={client} />);

    // Assert
    expect(await screen.findByRole("heading", { name: heading })).toBeDefined();
    expect(screen.getByText(line)).toBeDefined();
    expect(screen.queryByRole("region", { name: "Running now" })).toBeNull();
  });

  test.each<[string]>([["Add project leads to the page that adds one"]])("%s", async () => {
    // Arrange
    render(<Home client={clientWith({})} />);

    // Act
    const link = await screen.findByRole("link", { name: "Add project" });

    // Assert
    expect(link.getAttribute("href")).toBe("/add-project");
  });
});

describe("TestHomeFilter", () => {
  test.each<[string, string, string | undefined, string[]]>([
    ["a name", "FEAT", undefined, ["features"]],
    ["a description", "acme", undefined, ["ci"]],
    ["nothing matches", "zzz", undefined, []],
    ["a tag", "", "smoke", ["ci"]],
  ])("%s", async (_, query, tag, names) => {
    // Arrange
    render(<Home client={clientWith({})} tag={tag} />);
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    fireEvent.change(screen.getByLabelText("Filter projects"), { target: { value: query } });

    // Assert
    const projectCards = within(screen.getByRole("region", { name: "Projects" })).queryAllByRole(
      "article",
    );
    expect(projectCards.map((a) => a.querySelector("h2")?.textContent)).toEqual(names);
    if (names.length === 0) {
      expect(screen.getByText("No project matches.")).toBeDefined();
    }
  });

  test.each<[string]>([["a tag has a chip that clears it"]])("%s", async () => {
    // Arrange
    render(<Home client={clientWith({})} tag="smoke" />);
    await screen.findByRole("heading", { name: "2 projects" });

    // Act
    const chip = screen.getByRole("link", { name: "Tag: smoke , clear the filter" });

    // Assert
    expect(chip.getAttribute("href")).toBe("/");
  });

  test.each<[string]>([["a project's tag filters Home by it"]])("%s", async () => {
    // Arrange
    render(<Home client={clientWith({})} />);
    const link = await screen.findByRole("link", { name: "smoke" });

    // Act
    act(() => link.click());

    // Assert
    expect(window.location.pathname + window.location.search).toBe("/?tag=smoke");
  });
});

describe("TestHomeLive", () => {
  test.each<[string]>([["ExecutionCreateEvent: the project's card has a new latest execution"]])(
    "%s",
    async () => {
      // Arrange
      render(<Home client={clientWith({})} />);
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
      expect(card("features").textContent).toContain("Fresh run");
      expect(card("features").textContent).toContain("7 executions");
      expect(
        within(screen.getByRole("region", { name: "Running now" })).getAllByRole("article"),
      ).toHaveLength(5);
    },
  );

  test.each<[string]>([["ExecutionStateChangeEvent: a finished execution leaves Running now"]])(
    "%s",
    async () => {
      // Arrange
      render(<Home client={clientWith({})} />);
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
    render(
      <Home client={clientWith({ listExecutions, listProjects: async () => firstProjects })} />,
    );
    await act(async () => {
      for (let i = 0; i < 10; i++) {
        await Promise.resolve();
      }
    });
    const clockOf = (): string =>
      card("Release check").querySelector(".execution-clock")?.textContent ?? "";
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
    render(<Home client={client} />);

    // Assert
    expect((await screen.findByRole("status")).textContent).toContain(
      "Sauron is not answering; retrying.",
    );
  });
});

describe("TestHomeStop", () => {
  test.each<[string]>([["Stop opens the dialog and cancels"]])("%s", async () => {
    // Arrange
    const [cancelled] = (await executions()).items;
    if (cancelled === undefined) {
      throw new Error("execution-list.json is empty");
    }
    const cancelExecution = jest.fn(async (_id: string) => cancelled);
    render(<Home client={clientWith({ cancelExecution })} />);
    const stop = within(await screen.findByRole("article", { name: "Release check" })).getByRole(
      "button",
      { name: "Stop" },
    );
    act(() => stop.click());
    fireEvent.change(screen.getByLabelText<HTMLInputElement>("Type Release check to confirm"), {
      target: { value: "Release check" },
    });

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
