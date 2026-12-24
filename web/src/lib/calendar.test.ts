import { afterEach, describe, expect, it } from "vitest";
import {
  addDay,
  buildYearGrid,
  currentStreakHint,
  dayCountLabel,
  daysSoFar,
  formatDayRange,
  minutesLabel,
  neighbourDay,
  streakDisplay,
  todayIn,
  zonedDayRange,
} from "./calendar";
import { setDateLocale } from "./date";
import i18n from "@/i18n";

describe("month layout", () => {
  it("has twelve months with their real number of days", () => {
    const months = buildYearGrid(2024, []);
    expect(months).toHaveLength(12);
    expect(months.map((m) => m.length)).toEqual([
      31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31,
    ]);
    expect(buildYearGrid(2026, [])[1]).toHaveLength(28);
  });

  it("puts the data into the days and marks weekends", () => {
    const months = buildYearGrid(2026, [
      { date: "2026-03-07", count: 4, durationMs: 600000 },
    ]);
    expect(months[2]![6]).toEqual({
      date: "2026-03-07",
      day: 7,
      count: 4,
      durationMs: 600000,
      weekend: true, // Saturday
    });
    expect(months[2]![8]).toMatchObject({ count: 0, weekend: false });
  });
});

describe("moving through the days", () => {
  const today = "2026-12-24";
  const to = (from: string, key: string) => neighbourDay(from, key, today);

  it("goes a day left and right, across months", () => {
    expect(to("2026-03-01", "ArrowLeft")).toBe("2026-02-28");
    expect(to("2026-02-28", "ArrowRight")).toBe("2026-03-01");
  });

  it("goes the same date a month up and down", () => {
    expect(to("2026-04-15", "ArrowUp")).toBe("2026-03-15");
    expect(to("2026-04-15", "ArrowDown")).toBe("2026-05-15");
    // no 31 February: the last day of the month
    expect(to("2026-01-31", "ArrowDown")).toBe("2026-02-28");
  });

  it("goes to the ends of the month", () => {
    expect(to("2026-04-15", "Home")).toBe("2026-04-01");
    expect(to("2026-04-15", "End")).toBe("2026-04-30");
  });

  it("stays inside the year and never on a future day", () => {
    expect(to("2026-01-01", "ArrowLeft")).toBeNull();
    expect(to("2026-01-10", "ArrowUp")).toBeNull();
    expect(to("2025-12-31", "ArrowRight")).toBeNull();
    expect(to("2026-12-24", "ArrowRight")).toBeNull();
    expect(to("2026-12-10", "End")).toBe(today);
    expect(to("2026-11-30", "ArrowDown")).toBe(today);
    expect(to("2026-04-15", "a")).toBeNull();
  });
});

describe("day ranges in the user time zone", () => {
  it("Berlin winter day: 23:00 UTC to 22:59:59.999 UTC", () => {
    const r = zonedDayRange("2026-01-15", "Europe/Berlin");
    expect(r.start.toISOString()).toBe("2026-01-14T23:00:00.000Z");
    expect(r.end.toISOString()).toBe("2026-01-15T22:59:59.999Z");
  });

  it("DST start (23 hours)", () => {
    const r = zonedDayRange("2026-03-29", "Europe/Berlin");
    expect(r.start.toISOString()).toBe("2026-03-28T23:00:00.000Z");
    expect(r.end.toISOString()).toBe("2026-03-29T21:59:59.999Z");
  });

  it("a day whose midnight the clock skips starts at its first hour", () => {
    // Santiago jumps from 24:00 to 01:00, Sao Paulo did until 2019
    expect(
      zonedDayRange("2026-09-06", "America/Santiago").start.toISOString(),
    ).toBe("2026-09-06T04:00:00.000Z");
    expect(
      zonedDayRange("2018-11-04", "America/Sao_Paulo").start.toISOString(),
    ).toBe("2018-11-04T03:00:00.000Z");
    // and the day before ends right there
    expect(
      zonedDayRange("2018-11-03", "America/Sao_Paulo").end.toISOString(),
    ).toBe("2018-11-04T02:59:59.999Z");
  });

  it("a day whose midnight comes twice starts at the first one", () => {
    // Havana falls back from 01:00 to 00:00
    expect(
      zonedDayRange("2026-11-01", "America/Havana").start.toISOString(),
    ).toBe("2026-11-01T04:00:00.000Z");
  });

  it("other zones and UTC", () => {
    expect(
      zonedDayRange("2026-07-01", "America/New_York").start.toISOString(),
    ).toBe("2026-07-01T04:00:00.000Z");
    expect(zonedDayRange("2026-07-01", "UTC").end.toISOString()).toBe(
      "2026-07-01T23:59:59.999Z",
    );
  });

  it("today in a time zone", () => {
    const now = new Date("2026-12-04T23:30:00Z");
    expect(todayIn("Europe/Berlin", now)).toBe("2026-12-05");
    expect(todayIn("America/New_York", now)).toBe("2026-12-04");
  });

  it("day arithmetic across month ends", () => {
    expect(addDay("2026-02-28", 1)).toBe("2026-03-01");
    expect(addDay("2026-01-01", -1)).toBe("2025-12-31");
  });

  it("days so far in the year", () => {
    expect(daysSoFar(2025, "2026-12-04")).toBe(365);
    expect(daysSoFar(2026, "2026-01-01")).toBe(1);
    expect(daysSoFar(2026, "2026-12-04")).toBe(338);
    expect(daysSoFar(2027, "2026-12-04")).toBe(0);
  });
});

describe("streak display", () => {
  afterEach(() => setDateLocale("default"));

  it("labels days and ranges", () => {
    setDateLocale("de-DE");
    expect(dayCountLabel(1)).toBe("1 Tag");
    expect(dayCountLabel(1234)).toBe("1.234 Tage");
    expect(formatDayRange("2026-03-03", "2026-03-14")).toBe(
      "03.03. – 14.03.2026",
    );
    expect(formatDayRange("2025-12-28", "2026-01-04")).toBe(
      "28.12.2025 – 04.01.2026",
    );
    expect(formatDayRange("2026-03-03", "2026-03-03")).toBe("03.03.2026");
    expect(
      streakDisplay({ start: "2026-03-03", end: "2026-03-14", days: 12 }),
    ).toEqual({
      value: "12 Tage",
      detail: "03.03. – 14.03.2026",
    });
    expect(streakDisplay(null)).toEqual({ value: "–", detail: "Keine Serie" });
  });

  it("hint for the current streak", () => {
    setDateLocale("de-DE");
    expect(
      currentStreakHint(
        { start: "2026-12-01", end: "2026-12-04", days: 4 },
        "2026-12-04",
      ),
    ).toBe("Seit 01.12.2026, heute schon dabei.");
    expect(
      currentStreakHint(
        { start: "2026-12-01", end: "2026-12-03", days: 3 },
        "2026-12-04",
      ),
    ).toContain("Heute noch nichts");
    expect(currentStreakHint(null, "2026-12-04")).toContain("neue Serie");
  });
});

describe("minutes of a day", () => {
  it("cuts off like the table and the other figures", () => {
    expect(minutesLabel(59 * 60_000 + 31_000)).toBe(
      i18n.t("calendar:minutes", { n: "59" }),
    );
  });
});
