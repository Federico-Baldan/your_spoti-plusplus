import { useTranslation } from "react-i18next";
import type { DateId } from "@/api/types";
import { EmptyState } from "@/components/States";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import type { Interval } from "@/lib/intervals";
import { buildXYData, formatBucketLong, type SeriesPoint } from "@/lib/stats";
import { ChartCard } from "./chart-kit";
import { TrendLine } from "./TrendLine";

interface Props<R extends { _id: DateId | null }> {
  title: string;
  description: string;
  /** Query key, shared with the other charts of the same answer. */
  queryKey: unknown[];
  fetch: (interval: Interval) => Promise<R[]>;
  /** Plotted value of a row (null = skip the row). */
  value: (row: R) => number | null;
  /** The large figure, from all rows and the plotted points. */
  figure: (rows: R[], points: (SeriesPoint & { y: number })[]) => number | null;
  format: (v: number) => string;
  /** Only buckets with data (averages), no zero filling. */
  doNotFill?: boolean;
}

/** A figure that barely moves: the number, then its line over the period. */
export function TrendTile<R extends { _id: DateId | null }>({
  title,
  description,
  queryKey,
  fetch,
  value,
  figure,
  format,
  doNotFill,
}: Props<R>) {
  const { t } = useTranslation("charts");
  const q = useIntervalQuery(queryKey, fetch);
  const rows = q.data ?? [];
  const ungrouped = rows.length > 0 && rows[0]?._id == null;
  const points = rows.flatMap((r) => {
    const v = value(r);
    return v === null ? [] : [{ _id: r._id, value: v }];
  });
  const data = ungrouped
    ? []
    : buildXYData(points, q.interval.start, q.interval.end, doNotFill);
  const big = figure(rows, data);
  const buckets = data.map((d) => formatBucketLong(d.date, d.precision));

  return (
    <ChartCard
      title={title}
      description={description}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      fit
      height={140}
      empty={
        !q.isLoading && !q.error && (data.length === 0 || big === null) ? (
          <EmptyState title={t("noData")}>
            {ungrouped ? t("noHistory") : t("intervalLine.empty")}
          </EmptyState>
        ) : undefined
      }
      table={{
        columns: [t("columns.period"), title],
        rows: data.map((d, i) => [buckets[i]!, format(d.y)]),
      }}
    >
      {big !== null && data.length > 0 && (
        <>
          <p className="figure text-figure-lg mb-2">{format(big)}</p>
          <TrendLine
            values={data.map((d) => d.y)}
            buckets={buckets}
            format={format}
          />
        </>
      )}
    </ChartCard>
  );
}
