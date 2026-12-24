import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { TrendLine } from "./TrendLine";

describe("TrendLine", () => {
  const show = () =>
    render(
      <TrendLine
        values={[24, 31, 21]}
        buckets={["Januar", "Februar", "März"]}
        format={(v) => `${v} Künstler`}
      />,
    );

  it("says the lowest and the highest value under the line", () => {
    const { container } = show();
    expect(container).toHaveTextContent("Min 21 Künstler");
    expect(container).toHaveTextContent("Max 31 Künstler");
  });

  it("names every bucket, with one tab stop", () => {
    show();
    const marks = screen.getAllByRole("img");
    expect(marks.map((m) => m.getAttribute("aria-label"))).toEqual([
      "Januar: 24 Künstler",
      "Februar: 31 Künstler",
      "März: 21 Künstler",
    ]);
    expect(marks.filter((m) => m.tabIndex === 0)).toHaveLength(1);
    fireEvent.focus(marks[1]!);
    expect(screen.getByRole("tooltip")).toHaveTextContent("Februar");
  });
});
