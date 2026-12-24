import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { getLastPeriod, type Interval } from "@/lib/intervals";
import type { SeriesPoint } from "@/lib/stats";
import { previousColumns, type PreviousColumn } from "@/lib/time-axis";
import type { DateId } from "@/api/types";

/**
 * The buckets of the period before (the one the headline compares with), set
 * beside those of the current one. Empty for "All time", which has none, while
 * it loads and when it failed: the chart then stands alone.
 */
export function usePreviousColumns<R extends { _id: DateId | null }>(
  current: SeriesPoint[],
  queryKey: string,
  fetch: (interval: Interval) => Promise<R[]>,
  value: (row: R) => number | null,
  enabled = true,
): (PreviousColumn | undefined)[] {
  const { intervalDetail } = useApp();
  const compare = enabled && intervalDetail.type !== "userbased";
  const q = useIntervalQuery(
    [queryKey, "per", "previous"],
    (i) => fetch({ ...i, ...getLastPeriod(i.start, i.end) }),
    compare,
  );
  if (!compare || q.stale || !q.data) return [];
  const before = getLastPeriod(q.interval.start, q.interval.end);
  return previousColumns(
    current,
    q.data.flatMap((r) => {
      const v = value(r);
      return v === null ? [] : [{ _id: r._id, value: v }];
    }),
    before.start,
    before.end,
  );
}
