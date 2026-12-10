import { afterEach, describe, expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import { Modal } from "./modal";
import { SidePanel } from "./side-panel";

afterEach(cleanup);

describe("TestModal", () => {
  test.each<["small" | "wide" | "side", string]>([
    ["small", "modal"],
    ["wide", "modal modal-wide"],
    ["side", "modal side-panel"],
  ])("%s: class %s, a titled dialog with a labelled close button last", (size, className) => {
    // Arrange
    let closed = 0;
    const title = (
      <>
        Stop <span className="modal-subject">Release check</span>?
      </>
    );
    const actions = <button type="button">Cancel</button>;
    // Act
    render(
      size === "side" ? (
        <SidePanel title={title} open onClose={() => closed++} actions={actions}>
          <p>Body</p>
        </SidePanel>
      ) : (
        <Modal title={title} open size={size} onClose={() => closed++} actions={actions}>
          <p>Body</p>
        </Modal>
      ),
    );
    screen.getByRole("button", { name: "Close dialog" }).click();
    // Assert
    const dialog = screen.getByRole("dialog", { name: "Stop Release check ?" });
    expect(dialog.className).toBe(className);
    expect([...dialog.querySelectorAll("button")].map((b) => b.getAttribute("aria-label"))).toEqual(
      [null, "Close dialog"],
    );
    expect(dialog.querySelector(".modal-actions")?.textContent).toBe("Cancel");
    expect(closed).toBe(1);
  });
});
