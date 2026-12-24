import { describe, expect, it } from "vitest";
import { customRangePresets } from "./intervals";

const day = (d: Date) => [d.getFullYear(), d.getMonth() + 1, d.getDate()];

/** Start of the preset with that label (the tests run in German). */
const startOf = (now: Date, label: string) =>
  day(customRangePresets(now).find((p) => p.label === label)!.start);

describe("presets counted in months and years", () => {
  it("end on the last day of a shorter month", () => {
    expect(startOf(new Date(2026, 4, 31, 12), "Letzte 3 Monate")).toEqual([
      2026, 2, 28,
    ]);
    expect(startOf(new Date(2028, 1, 29, 12), "Letzte 12 Monate")).toEqual([
      2027, 2, 28,
    ]);
    expect(startOf(new Date(2028, 1, 29, 12), "Letzte 2 Jahre")).toEqual([
      2026, 2, 28,
    ]);
  });

  it("keep the day where the month has it", () => {
    expect(startOf(new Date(2026, 4, 15, 12), "Letzte 3 Monate")).toEqual([
      2026, 2, 15,
    ]);
    expect(startOf(new Date(2028, 1, 29, 12), "Letzte 10 Jahre")).toEqual([
      2018, 2, 28,
    ]);
  });
});
