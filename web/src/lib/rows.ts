// Data of the "one row per item" charts: a few items over the hours of the day
// or over time, on one shared scale.
import type {
  DateId,
  DifferentArtistsPerItem,
  GenreTimelineRow,
  HourRepartitionItem,
  Timesplit,
  TopArtist,
} from "@/api/types";
import type { Interval } from "./intervals";
import { fillBuckets, type SeriesPoint } from "./stats";

export interface RowSeries {
  id: string;
  name: string;
  values: number[];
  total: number;
}

const TOP = 5;

/** More day buckets than this make the per bucket artist lists too large. */
const MAX_DAY_BUCKETS = 45;

/** The bucket size for the calls that list every artist of each bucket. */
export function bucketDays(interval: Interval): Timesplit {
  const days = (interval.end.getTime() - interval.start.getTime()) / 86_400_000;
  return interval.timesplit === "day" && days > MAX_DAY_BUCKETS
    ? "month"
    : interval.timesplit;
}

/**
 * The five items played most over all hours, each with its 24 values. The
 * server lists the top 20 of each hour: an item outside them counts 0 there.
 */
export function hourRows(
  rows: HourRepartitionItem<{ name: string }>[],
  unknown = "?",
): RowSeries[] {
  const byId = new Map<string, RowSeries>();
  for (const r of rows) {
    for (const it of r.items) {
      let row = byId.get(it.itemId);
      if (!row) {
        row = {
          id: it.itemId,
          name: r.full_items[it.itemId]?.name ?? unknown,
          values: Array.from({ length: 24 }, () => 0),
          total: 0,
        };
        byId.set(it.itemId, row);
      }
      row.values[r.hour] = it.total;
      row.total += it.total;
    }
  }
  return [...byId.values()].sort((a, b) => b.total - a.total).slice(0, TOP);
}

/** Buckets of a dated per bucket answer, from start to end. */
function onAxis<R extends { _id: DateId | null }>(
  rows: R[],
  start: Date,
  end: Date,
  value: (row: R, i: number) => number,
  n: number,
): { buckets: SeriesPoint[]; values: number[][] } {
  const keys = Array.from({ length: n }, (_, i) => `v${i}`);
  const defaults = Object.fromEntries(keys.map((k) => [k, 0]));
  const data = fillBuckets(
    rows
      .filter((r): r is R & { _id: DateId } => r._id != null)
      .map((r) => ({
        _id: r._id,
        values: Object.fromEntries(keys.map((k, i) => [k, value(r, i)])),
      })),
    start,
    end,
    defaults,
  ) as (SeriesPoint & Record<string, number>)[];
  return {
    buckets: data.map(({ x, date, precision }) => ({ x, date, precision })),
    values: keys.map((k) => data.map((d) => d[k] ?? 0)),
  };
}

/**
 * The top artists over time: names and totals from the ranking (top/artists),
 * the plays of each bucket from different_artists_per. share is what the listed
 * artists make up of all plays.
 */
export function timeRows(
  top: TopArtist[],
  per: DifferentArtistsPerItem[],
  start: Date,
  end: Date,
): { rows: RowSeries[]; buckets: SeriesPoint[]; share: number } {
  const listed = top.slice(0, TOP);
  const { buckets, values } = onAxis(
    per,
    start,
    end,
    (r, i) => {
      const at = r.artists.findIndex((a) => a.id === listed[i]!.artist.id);
      return at < 0 ? 0 : (r.counts[at] ?? 0);
    },
    listed.length,
  );
  const all = listed[0]?.total_count ?? 0;
  return {
    rows: listed.map((a, i) => ({
      id: a.artist.id,
      name: a.artist.name,
      values: values[i] ?? [],
      total: a.count,
    })),
    buckets,
    share: all > 0 ? listed.reduce((s, a) => s + a.count, 0) / all : 0,
  };
}

/** The genres of the timeline, most played first. Never stacked: a play can
 * count for several of them. */
export function genreRows(
  rows: GenreTimelineRow[],
  start: Date,
  end: Date,
): { rows: RowSeries[]; buckets: SeriesPoint[] } {
  const totals = new Map<string, number>();
  for (const r of rows)
    for (const [g, v] of Object.entries(r.genres))
      totals.set(g, (totals.get(g) ?? 0) + v);
  const genres = [...totals.keys()].sort(
    (a, b) => totals.get(b)! - totals.get(a)!,
  );
  const { buckets, values } = onAxis(
    rows,
    start,
    end,
    (r, i) => r.genres[genres[i]!] ?? 0,
    genres.length,
  );
  return {
    rows: genres.map((g, i) => ({
      id: g,
      name: g,
      values: values[i] ?? [],
      total: totals.get(g)!,
    })),
    buckets,
  };
}

/** Average over plays of a per bucket average; null without any. */
export function weightedMean<R extends { count: number }>(
  rows: R[],
  value: (row: R) => number | null,
): number | null {
  let sum = 0;
  let n = 0;
  for (const r of rows) {
    const v = value(r);
    if (v === null || r.count <= 0) continue;
    sum += v * r.count;
    n += r.count;
  }
  return n > 0 ? sum / n : null;
}
