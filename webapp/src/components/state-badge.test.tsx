import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render } from "@testing-library/react";
import type { ExecutionState, ScenarioState } from "../api/types";
import { StateBadge } from "./state-badge";

afterEach(cleanup);

describe("TestStateBadge", () => {
  test.each<[ExecutionState | ScenarioState, string]>([
    ["STARTING", "badge badge-starting"],
    ["RUNNING", "badge badge-running"],
    ["CANCELLING", "badge badge-cancelling"],
    ["COMPLETE", "badge badge-complete"],
    ["STOPPED", "badge badge-stopped"],
    ["PASSED", "badge badge-passed"],
    ["FAILED", "badge badge-failed"],
    ["ERRORED", "badge badge-errored"],
    ["CANCELLED", "badge badge-cancelled"],
    ["PENDING", "badge badge-pending"],
    ["SKIPPED", "badge badge-skipped"],
  ])("%s", (state, className) => {
    // Arrange
    // Act
    const { container } = render(<StateBadge state={state} />);
    // Assert
    const badge = container.firstElementChild;
    expect(badge?.textContent).toBe(state);
    expect(badge?.className).toBe(className);
  });
});
