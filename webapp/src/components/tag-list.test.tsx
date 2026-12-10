import { afterEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { TagList } from "./tag-list";

afterEach(cleanup);

const shown = (): (string | null)[] => screen.queryAllByRole("link").map((l) => l.textContent);

describe("TestTagList", () => {
  test.each<[string, string[], string[], string | undefined]>([
    ["no tags: nothing", [], [], undefined],
    ["two tags: both", ["@release", "nightly"], ["@release", "nightly"], undefined],
    [
      "past two: one +N more chip",
      ["@release", "nightly", "smoke", "slow"],
      ["@release", "nightly"],
      "+2 more tags: smoke, slow",
    ],
  ])("%s", (_, tags, links, more) => {
    // Arrange
    // Act
    render(<TagList tags={tags} />);
    // Assert
    expect(shown()).toEqual(links);
    expect(screen.queryByRole("button")?.textContent).toBe(more);
  });

  test.each<[string, string[]]>([["+1 more shows every tag", ["a", "b", "c"]]])("%s", (_, tags) => {
    // Arrange
    render(<TagList tags={tags} />);
    // Act
    act(() => screen.getByRole("button").click());
    // Assert
    expect(shown()).toEqual(tags);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
