import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { intervalToDisplay, setDateLocale, setDateZone } from "./date";
import { customRangePresets, resolveInterval } from "./intervals";

// The server groups statistics in the profile's time zone, so interval bounds
// must be days of that zone, not of the browser. New York changed to daylight
// saving time on 8 March 2026.
describe("intervals in the profile time zone", () => {
  // Tuesday 10 March 2026, 01:30 in New York (05:30 UTC).
  const now = new Date("2026-03-10T05:30:00Z");

  beforeEach(() => {
    setDateLocale("de-DE");
    setDateZone("America/New_York");
  });
  afterEach(() => {
    setDateLocale("default");
    setDateZone(undefined);
  });

  it.each([
    ["today", "2026-03-10T04:00:00.000Z"],
    ["week", "2026-03-09T04:00:00.000Z"],
    ["month", "2026-03-01T05:00:00.000Z"],
    ["year", "2026-01-01T05:00:00.000Z"],
  ] as const)("starts %s at midnight there", (name, start) => {
    const i = resolveInterval({ type: "preset", name }, null, now);
    expect(i.start.toISOString()).toBe(start);
    expect(i.end).toBe(now);
  });

  it("uses those days in the range dialog too", () => {
    const ranges = customRangePresets(now)
      .slice(0, 4)
      .map((p) => [p.start.toISOString(), p.end.toISOString()]);
    expect(ranges).toEqual([
      ["2026-03-09T04:00:00.000Z", "2026-03-10T03:59:59.999Z"],
      ["2026-03-02T05:00:00.000Z", "2026-03-09T03:59:59.999Z"],
      ["2026-02-01T05:00:00.000Z", "2026-03-01T04:59:59.999Z"],
      ["2025-01-01T05:00:00.000Z", "2026-01-01T04:59:59.999Z"],
    ]);
  });

  it("shows the last day of a period, not the midnight that ends it", () => {
    setDateZone("UTC");
    // the period before "this year" ends where this year starts
    expect(
      intervalToDisplay(
        new Date("2025-01-08T00:00:00Z"),
        new Date("2026-01-01T00:00:00Z"),
      ),
    ).toBe("01/2025 – 12/2025");
  });

  it("keeps the day of a period that has only just started", () => {
    setDateZone("UTC");
    const midnight = new Date("2026-01-01T00:00:00Z");
    expect(intervalToDisplay(midnight, midnight)).toBe(
      "01.01.2026 – 01.01.2026",
    );
  });

  it("shows the dates of that zone", () => {
    setDateZone("Pacific/Auckland");
    expect(
      intervalToDisplay(
        new Date("2026-03-09T11:00:00Z"),
        new Date("2026-03-10T05:00:00Z"),
      ),
    ).toBe("10.03.2026 – 10.03.2026");
  });
});
