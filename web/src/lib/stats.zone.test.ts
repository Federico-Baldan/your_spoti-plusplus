import { afterEach, describe, expect, it, vi } from "vitest";
import { setDateZone } from "./date";
import { buildXYData } from "./stats";

// The server groups in the statistics' zone; the browser may be anywhere.
function zones(account: string, browser: string) {
  vi.stubEnv("TZ", browser);
  setDateZone(account);
}

afterEach(() => {
  setDateZone(undefined);
  vi.unstubAllEnvs();
});

const hours = (day: number, month: number, list: number[]) =>
  list.map((hour) => ({
    _id: { year: 2026, month, day, hour },
    value: hour + 1,
  }));

describe("buckets when the browser is in another time zone", () => {
  it.each([
    // account midnight of 24 December, 14:30 there
    ["America/Los_Angeles", "2026-12-24T08:00:00Z", "2026-12-24T22:30:00Z"],
    ["Pacific/Auckland", "2026-12-23T11:00:00Z", "2026-12-24T01:30:00Z"],
  ])("keeps every hour of today (%s)", (account, start, end) => {
    zones(account, "Europe/Rome");
    const list = Array.from({ length: 15 }, (_, i) => i);
    const data = buildXYData(
      hours(24, 12, list),
      new Date(start),
      new Date(end),
    );
    expect(data.map((d) => d.y)).toEqual(list.map((h) => h + 1));
    expect(data.map((d) => d.date.getHours())).toEqual(list);
  });

  it("has the twelve months of the year and no December before", () => {
    zones("Europe/Rome", "America/New_York");
    const data = buildXYData(
      [{ _id: { year: 2026, month: 1 }, value: 5 }],
      new Date("2025-12-31T23:00:00Z"),
      new Date("2026-12-24T12:00:00Z"),
    );
    expect(data).toHaveLength(12);
    expect(data[0]!.date).toEqual(new Date(2026, 0, 1));
    expect(data[0]!.y).toBe(5);
  });

  it("has no extra day before the week", () => {
    zones("Europe/Rome", "America/New_York");
    const data = buildXYData(
      [{ _id: { year: 2026, month: 12, day: 22 }, value: 2 }],
      new Date("2026-12-20T23:00:00Z"), // Monday the 21st in Rome
      new Date("2026-12-24T12:00:00Z"),
    );
    expect(data.map((d) => d.date.getDate())).toEqual([21, 22, 23, 24]);
    expect(data.map((d) => d.y)).toEqual([0, 2, 0, 0]);
  });

  it("skips the hour the account's clock skips", () => {
    zones("Europe/Rome", "UTC");
    const data = buildXYData(
      hours(29, 3, [0, 1, 3]),
      new Date("2026-03-28T23:00:00Z"),
      new Date("2026-03-29T01:30:00Z"), // 03:30 in Rome
    );
    expect(data.map((d) => d.date.getHours())).toEqual([0, 1, 3]);
    expect(data.map((d) => d.y)).toEqual([1, 2, 4]);
  });

  it("has the repeated hour once", () => {
    zones("Europe/Rome", "UTC");
    const data = buildXYData(
      hours(25, 10, [0, 1, 2, 3]),
      new Date("2026-10-24T22:00:00Z"),
      new Date("2026-10-25T02:30:00Z"), // 03:30 in Rome
    );
    expect(data.map((d) => d.y)).toEqual([1, 2, 3, 4]);
  });

  it("keeps the values on a day the browser's clock skips an hour", () => {
    zones("America/New_York", "Europe/Rome");
    const data = buildXYData(
      hours(29, 3, [0, 1, 2, 3, 4]),
      new Date("2026-03-29T04:00:00Z"),
      new Date("2026-03-29T08:30:00Z"), // 04:30 there
    );
    expect(data.map((d) => d.y)).toEqual([1, 2, 3, 4, 5]);
  });

  it("counts days across a change of the clock", () => {
    zones("America/Los_Angeles", "Europe/Rome");
    const data = buildXYData(
      [{ _id: { year: 2026, month: 3, day: 10 }, value: 3 }],
      new Date("2026-03-07T08:00:00Z"),
      new Date("2026-03-11T06:59:59Z"), // end of the 10th there
    );
    expect(data.map((d) => d.date.getDate())).toEqual([7, 8, 9, 10]);
    expect(data.map((d) => d.y)).toEqual([0, 0, 0, 3]);
  });
});
