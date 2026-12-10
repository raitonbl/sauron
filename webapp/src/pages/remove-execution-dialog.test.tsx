import { afterEach, describe, expect, jest, test } from "bun:test";
import { act, cleanup, render, screen } from "@testing-library/react";
import { golden } from "../../tests/live";
import { ApiError } from "../api/client";
import { arr } from "../api/decode";
import { decodeApiErrorBody, decodeExecution } from "../api/decoders";
import { RemoveExecutionDialog } from "./remove-execution-dialog";

const [execution] = arr(decodeExecution)(await golden("execution-list.json")).filter(
  (e) => e.state === "COMPLETE",
);
if (execution === undefined) {
  throw new Error("execution-list.json has no finished execution");
}

afterEach(cleanup);

describe("TestRemoveExecutionDialog", () => {
  test.each<[string, string | undefined, boolean]>([
    ["removed: the dialog closes", undefined, true],
    ["already removed elsewhere: the dialog closes", "NOT_FOUND", true],
    ["refused: the reason is told and the dialog stays", "NOT_FINISHED", false],
  ])("%s", async (_, code, closes) => {
    // Arrange
    const refusal =
      code === undefined
        ? undefined
        : new ApiError(409, decodeApiErrorBody(await golden(`error/${code}.json`)));
    const onClose = jest.fn();
    const onRemove = jest.fn(async () => {
      if (refusal !== undefined) {
        throw refusal;
      }
    });
    render(<RemoveExecutionDialog execution={execution} onClose={onClose} onRemove={onRemove} />);

    // Act
    await act(async () =>
      screen.getByRole("button", { name: "Remove execution", hidden: true }).click(),
    );

    // Assert
    expect(onRemove).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(closes ? 1 : 0);
    expect(screen.queryByRole("alert", { hidden: true })?.textContent).toBe(
      closes ? undefined : refusal?.body.reason,
    );
  });
});
