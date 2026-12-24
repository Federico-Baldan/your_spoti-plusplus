import { describe, expect, it } from "vitest";
import { dayToUtc } from "./calendar";
import { fromInputDate } from "./date";
import { isDay } from "./on-this-day";

describe("dates that no calendar has", () => {
  it("are not read as another day", () => {
    for (const d of ["2026-02-30", "2026-02-29", "2026-04-31", "2026-13-01"]) {
      expect(dayToUtc(d), d).toBeNaN();
      expect(fromInputDate(d), d).toBeNull();
    }
    for (const d of ["02-30", "04-31", "13-01"])
      expect(isDay(d), d).toBe(false);
  });

  it("leave the real ones alone", () => {
    expect(dayToUtc("2028-02-29")).toBe(Date.UTC(2028, 1, 29));
    expect(fromInputDate("2028-02-29")).toEqual(new Date(2028, 1, 29));
    for (const d of ["02-29", "01-31", "12-31"]) expect(isDay(d), d).toBe(true);
  });
});
