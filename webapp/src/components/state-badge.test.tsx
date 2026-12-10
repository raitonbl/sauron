import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render } from "@testing-library/react";
import type { ExecutionState, ScenarioState } from "../api/types";
import { StateBadge } from "./state-badge";

afterEach(cleanup);

describe("TestStateBadge", () => {
  test.each<[ExecutionState | ScenarioState, string, string]>([
    ["STARTING", "STARTING", "badge badge-starting"],
    ["RUNNING", "RUNNING", "badge badge-running"],
    ["CANCELLING", "CANCELLING", "badge badge-cancelling"],
    ["COMPLETE", "PASSED", "badge badge-passed"],
    ["STOPPED", "CANCELLED", "badge badge-cancelled"],
    ["PASSED", "PASSED", "badge badge-passed"],
    ["FAILED", "FAILED", "badge badge-failed"],
    ["ERRORED", "ERRORED", "badge badge-errored"],
    ["CANCELLED", "CANCELLED", "badge badge-cancelled"],
    ["PENDING", "PENDING", "badge badge-pending"],
    ["SKIPPED", "SKIPPED", "badge badge-skipped"],
  ])("%s is shown as %s", (state, word, className) => {
    // Arrange
    // Act
    const { container } = render(<StateBadge state={state} />);
    // Assert
    const badge = container.firstElementChild;
    expect(badge?.textContent).toBe(word);
    expect(badge?.className).toBe(className);
    expect(badge?.querySelector("svg[aria-hidden='true']")).not.toBeNull();
  });
});
