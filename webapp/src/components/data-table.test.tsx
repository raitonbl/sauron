import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { DataTable } from "./data-table";

afterEach(cleanup);

interface Row {
  name: string;
  file: string;
}

const ROWS: Row[] = [
  { name: "staging", file: "staging.preset.yaml" },
  { name: "prod", file: "prod.preset.yaml" },
];

describe("TestDataTable", () => {
  test.each<[string, boolean, string[], string[][]]>([
    [
      "without actions",
      false,
      ["Name", "File"],
      [
        ["staging", "staging.preset.yaml"],
        ["prod", "prod.preset.yaml"],
      ],
    ],
    [
      "with actions: a last column",
      true,
      ["Name", "File", "Actions"],
      [
        ["staging", "staging.preset.yaml", "Remove staging"],
        ["prod", "prod.preset.yaml", "Remove prod"],
      ],
    ],
  ])("%s", (_, withActions, heads, cells) => {
    // Arrange
    // Act
    render(
      <DataTable
        caption="Presets"
        columns={[
          { head: "Name", cell: (r: Row) => r.name },
          { head: "File", cell: (r: Row) => r.file },
        ]}
        rows={ROWS}
        rowKey={(r) => r.name}
        actions={withActions ? (r) => <button type="button">Remove {r.name}</button> : undefined}
      />,
    );
    // Assert
    expect(screen.getByRole("table", { name: "Presets" })).toBeDefined();
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(heads);
    expect(
      screen
        .getAllByRole("row")
        .slice(1)
        .map((r) => [...r.querySelectorAll("td")].map((c) => c.textContent)),
    ).toEqual(cells);
  });
});
