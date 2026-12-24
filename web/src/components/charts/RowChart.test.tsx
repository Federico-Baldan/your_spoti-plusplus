import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { RowChart } from "./RowChart";

const show = () =>
  render(
    <RowChart
      kind="columns"
      label="Top Künstler im Zeitverlauf"
      buckets={["Januar", "Februar", "März"]}
      ticks={[{ at: 0, text: "Jan" }]}
      format={(v) => `${v} Wiedergaben`}
      rows={[
        { id: "a", name: "Alpha", label: "Alpha", values: [4, 0, 2], total: 6 },
        { id: "b", name: "Beta", label: "Beta", values: [1, 1, 1], total: 3 },
      ]}
    />,
  );

const mark = (name: string) => screen.getByRole("img", { name });

describe("RowChart", () => {
  it("names every bucket of every row and has one tab stop", () => {
    show();
    const marks = screen.getAllByRole("img", { name: /Wiedergaben/ });
    expect(marks).toHaveLength(6);
    expect(marks.filter((m) => m.tabIndex === 0)).toHaveLength(1);
    expect(mark("Alpha, Januar: 4 Wiedergaben")).toHaveAttribute(
      "tabindex",
      "0",
    );
  });

  it("moves along a row and between rows with the arrows", () => {
    show();
    const first = mark("Alpha, Januar: 4 Wiedergaben");
    first.focus();
    fireEvent.keyDown(first, { key: "ArrowRight" });
    const second = mark("Alpha, Februar: 0 Wiedergaben");
    expect(second).toHaveFocus();
    fireEvent.keyDown(second, { key: "ArrowDown" });
    const below = mark("Beta, Februar: 1 Wiedergaben");
    expect(below).toHaveFocus();
    expect(below).toHaveAttribute("tabindex", "0");
    expect(first).toHaveAttribute("tabindex", "-1");
    fireEvent.keyDown(below, { key: "End" });
    expect(mark("Beta, März: 1 Wiedergaben")).toHaveFocus();
  });

  it("shows a tooltip for the focused mark and closes it with Escape", () => {
    show();
    const first = mark("Alpha, Januar: 4 Wiedergaben");
    fireEvent.focus(first);
    expect(screen.getByRole("tooltip")).toHaveTextContent("Alpha, Januar");
    fireEvent.keyDown(first, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });
});

describe("RowChart labels", () => {
  const months = (ticks: { at: number; text: string; short?: string }[]) =>
    render(
      <RowChart
        kind="columns"
        label="l"
        buckets={Array.from({ length: 10 }, (_, i) => `b${i}`)}
        ticks={ticks}
        format={String}
        rows={[
          {
            id: "a",
            name: "A",
            label: "A",
            values: Array.from({ length: 10 }, () => 1),
            total: 10,
          },
        ]}
      />,
    );

  it("never cuts a label that has no short form", () => {
    const { container } = months([{ at: 0, text: "15" }]);
    expect(container.querySelector("ul + div")!.textContent).toBe("15");
  });

  it("offers the short form for narrow screens", () => {
    const { container } = months([{ at: 0, text: "Jan", short: "J" }]);
    expect(container.querySelector("ul + div")!.textContent).toBe("JJan");
  });
});
