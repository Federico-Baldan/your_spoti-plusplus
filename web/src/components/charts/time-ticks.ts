import { formatBucketLong, type SeriesPoint } from "@/lib/stats";
import { axisLabel, axisTicks } from "@/lib/time-axis";

/** Bucket names and axis labels of a row chart over time. */
export function timeTicks(buckets: SeriesPoint[]) {
  const ticks = axisTicks(buckets);
  // Up to twelve months do not fit a phone in full: their first letter does.
  const short =
    buckets[0]?.precision === "month" &&
    buckets.length > 7 &&
    buckets.length <= 12;
  return {
    buckets: buckets.map((b) => formatBucketLong(b.date, b.precision)),
    ticks: buckets.flatMap((b, i) => {
      if (!ticks.includes(b.x)) return [];
      const text = axisLabel(b, buckets);
      return [{ at: i, text, ...(short && { short: text.slice(0, 1) }) }];
    }),
  };
}
