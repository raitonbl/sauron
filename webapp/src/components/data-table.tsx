import type { JSX, ReactNode } from "react";

export interface DataTableColumn<T> {
  head: string;
  cell: (row: T) => ReactNode;
}

interface DataTableProps<T> {
  // Spoken name of the table.
  caption: string;
  columns: readonly DataTableColumn<T>[];
  rows: readonly T[];
  rowKey: (row: T) => string;
  // The row's actions, as icon buttons, in a last column on the right.
  actions?: (row: T) => ReactNode;
}

export function DataTable<T>({
  caption,
  columns,
  rows,
  rowKey,
  actions,
}: DataTableProps<T>): JSX.Element {
  return (
    <div className="data-table-frame">
      <table className="data-table">
        <caption className="visually-hidden">{caption}</caption>
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.head} scope="col">
                {c.head}
              </th>
            ))}
            {actions !== undefined && (
              <th scope="col">
                <span className="visually-hidden">Actions</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={rowKey(row)}>
              {columns.map((c) => (
                <td key={c.head}>{c.cell(row)}</td>
              ))}
              {actions !== undefined && (
                <td>
                  <div className="data-table-actions">{actions(row)}</div>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
