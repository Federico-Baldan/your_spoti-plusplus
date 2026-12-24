import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { zonedDayRange } from "./calendar";
import { setDateLocale } from "./date";
import { periodName } from "./story";

// The days of an interval are days of the statistics' zone, which can be far
// ahead of or behind the browser's.
describe("period names in the profile time zone", () => {
  beforeEach(() => setDateLocale("de-DE"));
  afterEach(() => setDateLocale("default"));

  it.each(["Pacific/Kiritimati", "Pacific/Pago_Pago"])(
    "names the month and the day of %s",
    (zone) => {
      const month = {
        start: zonedDayRange("2026-12-01", zone).start,
        end: zonedDayRange("2026-12-31", zone).end,
        timesplit: "day" as const,
      };
      expect(periodName({ type: "preset", name: "month" }, month, zone)).toBe(
        "Dezember 2026",
      );
      const day = {
        ...zonedDayRange("2026-12-01", zone),
        timesplit: "day" as const,
      };
      expect(periodName({ type: "custom", ...day }, day, zone)).toBe(
        "01.12.2026",
      );
    },
  );
});
