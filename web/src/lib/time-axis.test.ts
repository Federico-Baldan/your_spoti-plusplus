import { describe, expect, it } from "vitest";
import { fillBuckets } from "./stats";
import {
  averageOf,
  axisTicks,
  currentBucket,
  previousColumns,
  valueLabels,
} from "./time-axis";

const days = (n: number, values: Record<number, number> = {}) =>
  fillBuckets(
    Array.from({ length: n }, (_, i) => ({
      _id: { year: 2026, month: 3, day: i + 1 },
      values: { y: values[i + 1] ?? 0 },
    })),
    new Date(2026, 2, 1),
    new Date(2026, 2, n, 23),
    { y: 0 },
  );

describe("time axis", () => {
  it("labels every day of a week and every seventh of a month", () => {
    expect(axisTicks(days(7))).toEqual([0, 1, 2, 3, 4, 5, 6]);
    expect(axisTicks(days(31))).toEqual([0, 7, 14, 21, 28]);
  });

  it("finds the running bucket", () => {
    expect(currentBucket(days(7), new Date(2026, 2, 3, 12))).toBe(2);
    expect(currentBucket(days(7), new Date(2026, 3, 3))).toBe(-1);
  });

  it("prints every value of a week, peak and today of a month", () => {
    const week = days(7, { 2: 4, 5: 9 });
    expect([...valueLabels(week, 60)]).toEqual([1, 4]);
    const month = days(31, { 2: 4, 5: 9, 20: 1 });
    const now = new Date(2026, 2, 20, 12);
    expect([...valueLabels(month, 14, now)]).toEqual([4, 19]);
  });
});

describe("columns", () => {
  it("prints every value once a column has 30px, however many there are", () => {
    const month = days(31, { 2: 4, 5: 9, 20: 1 });
    expect([...valueLabels(month, 34)]).toEqual([1, 4, 19]);
    // too wide a number for the slot: back to the peak and the running bucket
    const wide = days(31, { 5: 999999 });
    expect([...valueLabels(wide, 34, new Date(2026, 2, 20), 7)]).toEqual([4]);
  });

  it("averages the complete buckets, without the running and future ones", () => {
    const week = days(7, { 1: 2, 2: 4, 3: 100, 4: 50 });
    expect(averageOf(week, new Date(2026, 2, 3, 12))).toBe(3);
    // nothing is complete yet: all buckets
    expect(averageOf(days(1, { 1: 8 }), new Date(2026, 2, 1, 12))).toBe(8);
    // a past period: every bucket counts, silent ones too
    expect(averageOf(days(4, { 1: 8 }), new Date(2026, 5, 1))).toBe(2);
    expect(averageOf(days(4), new Date(2026, 5, 1))).toBeNull();
  });

  it("sets the period before beside each bucket by position", () => {
    // December 1 to 3 against the three days before
    const current = fillBuckets(
      [{ _id: { year: 2026, month: 12, day: 1 }, values: { y: 1 } }],
      new Date(2026, 11, 1),
      new Date(2026, 11, 3, 23),
      { y: 0 },
    );
    const previous = previousColumns(
      current,
      [{ _id: { year: 2026, month: 11, day: 29 }, value: 7 }],
      new Date(2026, 10, 28),
      new Date(2026, 10, 30, 23),
    );
    expect(previous.map((p) => [p?.date.getDate(), p?.y])).toEqual([
      [28, 0],
      [29, 7],
      [30, 0],
    ]);
  });

  it("marks a first bucket the period before only partly covers", () => {
    const current = days(2);
    const previous = previousColumns(
      current,
      [{ _id: { year: 2025, month: 1 }, value: 7 }],
      new Date(2025, 0, 9),
      new Date(2025, 1, 20),
    );
    expect(previous[0]?.partialFrom?.getDate()).toBe(9);
    expect(previous[1]?.partialFrom).toBeUndefined();
  });

  it("has nothing to set beside an empty answer", () => {
    expect(
      previousColumns(
        days(3),
        [],
        new Date(2026, 1, 26),
        new Date(2026, 1, 28),
      ),
    ).toEqual([]);
  });
});
