import {
  useRef,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type PointerEvent,
} from "react";

export interface Mark {
  row: number;
  col: number;
}

interface Active extends Mark {
  /** Top centre of the mark, in percent of the chart's width and in pixels. */
  x: number;
  y: number;
}

/**
 * Hover and keyboard for a hand drawn chart: one tab stop, arrows move between
 * its marks (rows x cols), the mark under the pointer or focus is the active
 * one. root goes on the element the tooltip is placed in.
 */
export function useMarks(
  rows: number,
  cols: number,
  start: Mark = { row: 0, col: 0 },
  /** A dial: after the last column comes the first. */
  wrap = false,
) {
  const root = useRef<HTMLDivElement>(null);
  const [moved, setMoved] = useState<Mark | null>(null);
  const [active, setActive] = useState<Active | null>(null);
  const at = moved ?? start;
  const cursor = {
    row: Math.min(at.row, rows - 1),
    col: Math.min(at.col, cols - 1),
  };

  const show = (el: Element, row: number, col: number) => {
    const box = root.current!.getBoundingClientRect();
    const r = el.getBoundingClientRect();
    const x = box.width
      ? ((r.left + r.width / 2 - box.left) / box.width) * 100
      : 50;
    setActive({ row, col, x, y: r.top - box.top });
  };

  const focusOn = (row: number, col: number) =>
    root.current
      ?.querySelector<HTMLElement>(`[data-mark="${row}:${col}"]`)
      ?.focus();

  const mark = (row: number, col: number) => ({
    "data-mark": `${row}:${col}`,
    role: "img",
    tabIndex: row === cursor.row && col === cursor.col ? 0 : -1,
    onFocus: (e: FocusEvent<Element>) => {
      setMoved({ row, col });
      show(e.currentTarget, row, col);
    },
    onBlur: () => setActive(null),
    onPointerEnter: (e: PointerEvent<Element>) =>
      show(e.currentTarget, row, col),
    onPointerLeave: () => setActive(null),
    onKeyDown: (e: KeyboardEvent) => {
      if (e.key === "Escape") return setActive(null);
      const step = (d: number) =>
        wrap
          ? (col + d + cols) % cols
          : Math.max(0, Math.min(cols - 1, col + d));
      const next: Record<string, [number, number]> = {
        ArrowLeft: [row, step(-1)],
        ArrowRight: [row, step(1)],
        ArrowUp: [Math.max(0, row - 1), col],
        ArrowDown: [Math.min(rows - 1, row + 1), col],
        Home: [row, 0],
        End: [row, cols - 1],
      };
      const to = next[e.key];
      if (!to) return;
      e.preventDefault();
      focusOn(...to);
    },
  });

  return { root, active, mark };
}
