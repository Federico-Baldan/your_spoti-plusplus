import { describe, expect, it } from "vitest";
import type {
  Artist,
  DifferentArtistsPerItem,
  HourRepartitionItem,
  TopArtist,
} from "@/api/types";
import {
  bucketDays,
  genreRows,
  hourRows,
  timeRows,
  weightedMean,
} from "./rows";

const named = (id: string) => ({ id, name: id.toUpperCase() });
const hour = (
  h: number,
  items: [string, number][],
): HourRepartitionItem<{ name: string }> => ({
  hour: h,
  total: items.reduce((a, [, n]) => a + n, 0),
  items: items.map(([itemId, total]) => ({ itemId, total })),
  full_items: Object.fromEntries(items.map(([id]) => [id, named(id)])),
});

describe("rows by hour", () => {
  it("keeps the five biggest, 24 values each, and no Other row", () => {
    const rows = hourRows([
      hour(0, [
        ["a", 3],
        ["b", 1],
        ["c", 9],
        ["d", 4],
        ["e", 5],
        ["f", 2],
      ]),
      hour(23, [
        ["a", 10],
        ["b", 1],
      ]),
    ]);
    expect(rows.map((r) => [r.id, r.total])).toEqual([
      ["a", 13],
      ["c", 9],
      ["e", 5],
      ["d", 4],
      ["b", 2],
    ]);
    expect(rows[0]!.name).toBe("A");
    expect(rows[0]!.values).toHaveLength(24);
    expect([rows[0]!.values[0], rows[0]!.values[23]]).toEqual([3, 10]);
    // outside an hour's list it counts 0
    expect(rows[1]!.values[23]).toBe(0);
  });
});

const artist = (id: string) =>
  ({ ...named(id), images: [] }) as unknown as Artist;
const top = (id: string, count: number) =>
  ({ artist: artist(id), count, total_count: 100 }) as TopArtist;
const month = (
  m: number,
  counts: [string, number][],
): DifferentArtistsPerItem => ({
  _id: { year: 2026, month: m },
  artists: counts.map(([id]) => artist(id)),
  counts: counts.map(([, n]) => n),
  differents: counts.length,
});

describe("rows over time", () => {
  it("takes names and totals from the ranking, buckets from the counts", () => {
    const { rows, buckets, share } = timeRows(
      [top("a", 20), top("b", 11)],
      [
        month(1, [
          ["x", 50],
          ["a", 4],
        ]),
        month(3, [["b", 7]]),
      ],
      new Date(2026, 0, 1),
      new Date(2026, 2, 20),
    );
    expect(rows.map((r) => [r.id, r.total, r.values])).toEqual([
      ["a", 20, [4, 0, 0]],
      ["b", 11, [0, 0, 7]],
    ]);
    expect(buckets.map((b) => b.date.getMonth())).toEqual([0, 1, 2]);
    expect(share).toBeCloseTo(0.31);
  });

  it("has no buckets without dated rows", () => {
    expect(
      timeRows([top("a", 1)], [], new Date(2026, 0, 1), new Date(2026, 1, 1))
        .buckets,
    ).toEqual([]);
  });

  it("asks for days only up to 45 of them", () => {
    const start = new Date(2026, 0, 1);
    const after = (n: number) => new Date(2026, 0, 1 + n);
    expect(bucketDays({ start, end: after(31), timesplit: "day" })).toBe("day");
    expect(bucketDays({ start, end: after(46), timesplit: "day" })).toBe(
      "month",
    );
    expect(bucketDays({ start, end: after(700), timesplit: "month" })).toBe(
      "month",
    );
  });
});

describe("genre rows", () => {
  it("orders by plays and fills silent buckets", () => {
    const { rows, buckets } = genreRows(
      [
        {
          _id: { year: 2026, month: 1 },
          total: 10,
          genres: { jazz: 2, "trip.hop": 5 },
        },
        { _id: { year: 2026, month: 3 }, total: 4, genres: { jazz: 4 } },
      ],
      new Date(2026, 0, 1),
      new Date(2026, 2, 2),
    );
    expect(rows.map((r) => [r.name, r.total, r.values])).toEqual([
      ["jazz", 6, [2, 0, 4]],
      ["trip.hop", 5, [5, 0, 0]],
    ]);
    expect(buckets).toHaveLength(3);
  });
});

describe("weighted mean", () => {
  it("weighs every bucket by its plays", () => {
    expect(
      weightedMean(
        [
          { count: 3, v: 2020 },
          { count: 1, v: 2000 },
          { count: 0, v: null },
        ],
        (r) => r.v,
      ),
    ).toBe(2015);
  });

  it("is null without plays", () => {
    expect(weightedMean([{ count: 0, v: 1 }], (r) => r.v)).toBeNull();
  });
});
