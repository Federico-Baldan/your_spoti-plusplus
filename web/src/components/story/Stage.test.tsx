import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useState } from "react";
import { Stage } from "./Stage";

let reduced = false;
beforeEach(() => {
  reduced = false;
  vi.stubGlobal(
    "matchMedia",
    (query: string) =>
      ({
        matches: reduced && query.includes("reduce"),
        addEventListener: () => {},
        removeEventListener: () => {},
      }) as unknown as MediaQueryList,
  );
  // jsdom has no PointerEvent: without it events carry no coordinates.
  vi.stubGlobal("PointerEvent", class extends MouseEvent {});
});

const slides = [
  { id: "a", ready: true },
  { id: "b", ready: true },
  { id: "c", ready: false },
];
const onClose = vi.fn();

function Harness() {
  const [index, setIndex] = useState(0);
  const id = slides[index]!.id;
  return (
    <Stage
      name="Hörgeschichte"
      period="2026"
      slides={slides}
      index={index}
      onIndex={setIndex}
      onClose={onClose}
      tone="light"
      ground="night"
      field="var(--story-night)"
    >
      <h2>Folie {id}</h2>
      <a href="#x">Verweis</a>
    </Stage>
  );
}

const stage = () => screen.getByRole("main");
const slide = () =>
  document.querySelector("[aria-roledescription='slide']") as HTMLElement;
const position = () => slide().getAttribute("aria-label");
const running = () => document.querySelector(".story-bars .run");
// jsdom has no AnimationEvent, and React then listens to the prefixed name.
const fill = () => {
  const el = running()!;
  const event = Object.assign(
    new Event("webkitAnimationEnd", { bubbles: true }),
    { animationName: "st-fill" },
  );
  el.dispatchEvent(event);
};

/** A pointer from one x to another on the empty part of the stage. */
const touch = (x: number, toX = x, target: Element = slide()) => {
  fireEvent.pointerDown(target, { clientX: x, clientY: 100 });
  fireEvent.pointerUp(target, { clientX: toX, clientY: 100 });
};

describe("Stage", () => {
  it("is a carousel that names the slide", () => {
    render(<Harness />);
    expect(stage()).toHaveAttribute("aria-roledescription", "carousel");
    expect(position()).toBe("1 / 3");
    expect(screen.getByRole("button", { name: "Zurück" })).toBeDisabled();
  });

  it("moves with the arrows and the buttons and says where it is", () => {
    render(<Harness />);
    fireEvent.keyDown(document.body, { key: "ArrowRight" });
    expect(position()).toBe("2 / 3");
    expect(document.querySelector("[aria-live]")).toHaveTextContent(
      "2 / 3. Folie b",
    );
    fireEvent.click(screen.getByRole("button", { name: "Zurück" }));
    expect(position()).toBe("1 / 3");
    fireEvent.click(screen.getByRole("button", { name: "Weiter" }));
    fireEvent.keyDown(document.body, { key: "ArrowRight" });
    fireEvent.keyDown(document.body, { key: "ArrowRight" });
    expect(position()).toBe("3 / 3");
  });

  it("closes with Escape", () => {
    render(<Harness />);
    fireEvent.keyDown(document.body, { key: "Escape" });
    expect(onClose).toHaveBeenCalled();
  });

  it("advances when the segment is full, not past the end or unready", () => {
    render(<Harness />);
    act(() => {
      fill();
    });
    expect(position()).toBe("2 / 3");
    act(() => {
      fill();
    });
    // the third one is still loading: nothing runs
    expect(position()).toBe("3 / 3");
    expect(running()).toBeNull();
  });

  it("holds with the button, Space and a pressed finger", () => {
    render(<Harness />);
    const paused = () => stage().classList.contains("paused");
    fireEvent.click(screen.getByRole("button", { name: "Anhalten" }));
    expect(paused()).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Abspielen" }));
    expect(paused()).toBe(false);
    fireEvent.keyDown(document.body, { key: " " });
    expect(paused()).toBe(true);
    fireEvent.keyDown(document.body, { key: " " });
    fireEvent.pointerDown(slide(), { clientX: 500, clientY: 100 });
    expect(paused()).toBe(true);
    fireEvent.pointerCancel(slide());
    expect(paused()).toBe(false);
  });

  it("holds while something on the slide has the focus, until it changes", () => {
    render(<Harness />);
    const paused = () => stage().classList.contains("paused");
    fireEvent.focus(screen.getByRole("link", { name: "Verweis" }));
    expect(paused()).toBe(true);
    fireEvent.keyDown(document.body, { key: "ArrowRight" });
    expect(paused()).toBe(false);
  });

  it("lets go of what was hovered once its slide is gone", () => {
    render(<Harness />);
    const paused = () => stage().classList.contains("paused");
    fireEvent.pointerOver(screen.getByRole("link", { name: "Verweis" }));
    expect(paused()).toBe(true);
    fireEvent.keyDown(document.body, { key: "ArrowRight" });
    fireEvent.keyDown(document.body, { key: "ArrowLeft" });
    expect(paused()).toBe(false);
  });

  it("leaves Escape to a dialog that already used it", () => {
    onClose.mockClear();
    render(<Harness />);
    const escape = new KeyboardEvent("keydown", {
      key: "Escape",
      bubbles: true,
      cancelable: true,
    });
    escape.preventDefault();
    document.body.dispatchEvent(escape);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("goes back on a tap left, on on a tap right and with swipes", () => {
    render(<Harness />);
    const width = window.innerWidth;
    act(() => touch(width * 0.8));
    expect(position()).toBe("2 / 3");
    act(() => touch(width * 0.1));
    expect(position()).toBe("1 / 3");
    act(() => touch(300, 200));
    expect(position()).toBe("2 / 3");
    act(() => touch(200, 300));
    expect(position()).toBe("1 / 3");
  });

  it("swipes from a link without following it, but a tap stays with it", () => {
    render(<Harness />);
    const link = () => screen.getByRole("link", { name: "Verweis" });
    act(() => touch(800, 800, link()));
    expect(position()).toBe("1 / 3");
    act(() => touch(300, 200, link()));
    expect(position()).toBe("2 / 3");
    const click = new MouseEvent("click", { bubbles: true, cancelable: true });
    act(() => {
      link().dispatchEvent(click);
    });
    expect(click.defaultPrevented).toBe(true);
  });

  it("does not move by itself with reduced motion", () => {
    reduced = true;
    render(<Harness />);
    expect(running()).toBeNull();
    expect(screen.queryByRole("button", { name: "Anhalten" })).toBeNull();
    expect(slide().classList).not.toContain("in");
  });
});
