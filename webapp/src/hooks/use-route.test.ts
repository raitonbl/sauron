import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { Route } from "../lib/route";
import { type LeaveGuard, useLeaveGuard, useRoute } from "./use-route";

const PLUGINS: Route = { page: "plugins" };
const CONFIGURATION: Route = { page: "configuration" };

interface Page {
  navigate: (to: Route) => void;
  guard: LeaveGuard;
}

const page = (active: boolean): { result: { current: Page }; unmount: () => void } =>
  renderHook(() => ({ navigate: useRoute().navigate, guard: useLeaveGuard(active) }));

beforeEach(() => {
  window.history.replaceState(null, "", "/");
});

afterEach(cleanup);

describe("TestUseRoute", () => {
  interface Row {
    name: string;
    act: () => Page;
    path: string;
    pending: Route | undefined;
  }

  test.each<Row>([
    {
      name: "an active guard holds navigate as pending",
      act: () => {
        const { result } = page(true);
        act(() => result.current.navigate(PLUGINS));
        return result.current;
      },
      path: "/",
      pending: PLUGINS,
    },
    {
      name: "the cleanup of an older guard leaves a newer guard's blocker",
      act: () => {
        const older = page(true);
        const newer = page(true);
        older.unmount();
        act(() => newer.result.current.navigate(PLUGINS));
        return newer.result.current;
      },
      path: "/",
      pending: PLUGINS,
    },
    {
      name: "leave navigates to the pending route",
      act: () => {
        const { result } = page(true);
        act(() => result.current.navigate(PLUGINS));
        act(() => result.current.guard.leave());
        return result.current;
      },
      path: "/plugins",
      pending: undefined,
    },
    {
      name: "leave clears the blocker: the next navigate goes at once",
      act: () => {
        const { result } = page(true);
        act(() => result.current.navigate(PLUGINS));
        act(() => result.current.guard.leave());
        act(() => result.current.navigate(CONFIGURATION));
        return result.current;
      },
      path: "/configuration",
      pending: undefined,
    },
    {
      name: "no active guard: navigate goes at once",
      act: () => {
        const { result } = page(false);
        act(() => result.current.navigate(PLUGINS));
        return result.current;
      },
      path: "/plugins",
      pending: undefined,
    },
  ])("$name", ({ act: run, path, pending }) => {
    // Arrange (in the row)

    // Act
    const got = run();

    // Assert
    expect(window.location.pathname).toBe(path);
    expect(got.guard.pending).toEqual(pending);
  });
});
