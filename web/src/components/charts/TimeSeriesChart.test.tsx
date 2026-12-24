import { cloneElement, useEffect, type ReactElement } from "react";
import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { compareLayout } from "./compare-layout";
import { TimeSeriesChart } from "./TimeSeriesChart";

// jsdom has no layout: the container hands the chart the width under test.
const box = vi.hoisted(() => ({ width: 600, height: 300 }));
vi.mock("recharts", async (original) => ({
  ...(await original<typeof import("recharts")>()),
  ResponsiveContainer: function Sized({
    children,
    onResize,
  }: {
    children: ReactElement<{ width: number; height: number }>;
    onResize?: (w: number, h: number) => void;
  }) {
    useEffect(() => onResize?.(box.width, box.height), [onResize]);
    return cloneElement(children, box);
  },
}));

/** Left and right edge of a column path of marks.columnPath. */
function edges(g: Element) {
  const d = g.querySelector("path")!.getAttribute("d")!;
  const [x, , , , , radius, , inner] = d.match(/-?[\d.]+/g)!.map(Number);
  return { left: x!, right: x! + inner! + 2 * radius! };
}

const months = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    x: i,
    y: 40 + i,
    date: new Date(2020, 0, i + 1),
    precision: "day" as const,
  }));

const before = (n: number) =>
  months(n).map((m, i) => ({ date: m.date, y: 60 - i }));

const chart = (n: number, previous: ReturnType<typeof before>) => (
  <TimeSeriesChart
    data={months(n)}
    previous={previous}
    valueFormat={String}
    valueLabel="Stunden"
    hideYAxis
  />
);

function draw(width: number, n: number) {
  box.width = width;
  // The chart reads its colours from the theme, which jsdom does not load.
  document.documentElement.style.setProperty("--axis", "#888888");
  return render(chart(n, before(n))).container;
}

const marks = (c: Element, kind: string) => [
  ...c.querySelectorAll(`.chart-mark-${kind}`),
];

describe("TimeSeriesChart with the period before", () => {
  it.each([
    ["a year on a desktop", 1200, 12],
    ["a year on a phone", 358, 12],
    ["a month on a desktop", 1200, 31],
  ])(
    "draws two separate columns side by side for %s",
    (_name, width, buckets) => {
      const c = draw(width, buckets);
      const prev = marks(c, "previous").map(edges);
      const now = marks(c, "current").map(edges);
      expect(prev).toHaveLength(buckets);
      expect(now).toHaveLength(buckets);
      prev.forEach((p, i) => {
        const n = now[i]!;
        // Previous first, then a gap: nothing of it hides behind this period.
        expect(n.left - p.right).toBeGreaterThanOrEqual(1.5);
        expect(p.right - p.left).toBeGreaterThanOrEqual(4);
        expect(n.right - n.left).toBeGreaterThanOrEqual(5);
        // And the next pair stays further away than the two of one pair.
        const next = prev[i + 1];
        if (next) expect(next.left - n.right).toBeGreaterThan(n.left - p.right);
      });
    },
  );

  // The two periods are two requests: either may answer first, and switching
  // the period drops the one before until it is loaded again.
  it.each([
    ["is there from the start", [12]],
    ["arrives after this period", [0, 12]],
    ["leaves and comes back", [12, 0, 12]],
    ["arrives late, leaves and comes back", [0, 12, 0, 12]],
  ])("stays on the left when it %s", (_name, steps) => {
    box.width = 1200;
    const at = (n: number) => chart(12, before(n));
    const view = render(at(steps[0]!));
    for (const n of steps.slice(1)) view.rerender(at(n));
    const prev = marks(view.container, "previous").map(edges);
    const now = marks(view.container, "current").map(edges);
    expect(prev).toHaveLength(12);
    expect(now).toHaveLength(12);
    prev.forEach((p, i) => expect(p.right).toBeLessThan(now[i]!.left));
  });

  it("outlines the columns of the period before", () => {
    const c = draw(1200, 12);
    for (const g of marks(c, "previous"))
      expect(g.querySelector("path[stroke-width]")).not.toBeNull();
  });

  it("marks the height of the period before where two columns do not fit", () => {
    const c = draw(358, 31);
    const now = marks(c, "current").map(edges);
    const lines = [...c.querySelectorAll(".chart-mark-previous line")];
    expect(now).toHaveLength(31);
    expect(lines).toHaveLength(31);
    lines.forEach((l, i) => {
      const x1 = Number(l.getAttribute("x1"));
      const x2 = Number(l.getAttribute("x2"));
      const n = now[i]!;
      // Across the column it belongs to, not beside it.
      expect(x1).toBeLessThanOrEqual(n.left);
      expect(x2).toBeGreaterThanOrEqual(n.right);
      expect(l.getAttribute("y1")).toBe(l.getAttribute("y2"));
    });
  });
});

describe("compareLayout", () => {
  it("gives two columns a small gap, or a mark when the slot is too thin", () => {
    expect(compareLayout(106)).toEqual({ mode: "pair", width: 28, gap: 3 });
    expect(compareLayout(29.5)).toEqual({ mode: "pair", width: 10, gap: 2 });
    expect(compareLayout(11.4).mode).toBe("mark");
  });
});
