import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { Pager } from "./pager";

afterEach(cleanup);

const button = (name: string): HTMLButtonElement => screen.getByRole("button", { name });

describe("TestPager", () => {
  test.each<[string, number, number, string, boolean, boolean, number[]]>([
    ["first page", 0, 30, "1 to 12 of 30", true, false, [12]],
    ["middle page", 12, 30, "13 to 24 of 30", false, false, [0, 24]],
    ["last page, part full", 24, 30, "25 to 30 of 30", false, true, [12]],
    ["one page", 0, 5, "1 to 5 of 5", true, true, []],
  ])("%s", (_, offset, total, range, noPrevious, noNext, asked) => {
    // Arrange
    const got: number[] = [];
    render(
      <Pager
        label="Files"
        offset={offset}
        limit={12}
        total={total}
        onChange={(o) => got.push(o)}
      />,
    );
    // Act
    button("Previous page").click();
    button("Next page").click();
    // Assert
    expect(screen.getByRole("navigation", { name: "Files pages" }).textContent).toBe(range);
    expect(button("Previous page").disabled).toBe(noPrevious);
    expect(button("Next page").disabled).toBe(noNext);
    expect(got).toEqual(asked);
  });

  test.each<[string]>([["nothing to page"]])("%s: no pager", () => {
    // Arrange
    // Act
    const { container } = render(
      <Pager label="Files" offset={0} limit={12} total={0} onChange={() => {}} />,
    );
    // Assert
    expect(container.firstChild).toBeNull();
  });
});
