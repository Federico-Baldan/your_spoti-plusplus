import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { DateId } from "@/api/types";
import { EmptyState } from "@/components/States";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import type { Interval } from "@/lib/intervals";
import { buildXYData, formatBucketLong } from "@/lib/stats";
import { usePreviousColumns } from "@/hooks/use-previous-columns";
import { averageOf } from "@/lib/time-axis";
import { ChartCard, SeriesKey } from "./chart-kit";
import { seriesKey } from "./series-key";
import { TimeSeriesChart } from "./TimeSeriesChart";

interface Props<R extends { _id: DateId | null }> {
  title: string;
  description?: string;
  /** Query key part, e.g. "songs-per". */
  queryKey: string;
  fetch: (interval: Interval) => Promise<R[]>;
  /** Plotted value of a row (null = skip the row). */
  value: (row: R) => number | null;
  valueFormat: (v: number) => string;
  valueLabel: string;
  yFormat?: (v: number) => string;
  /** Only buckets with data (averages), no zero filling. */
  doNotFill?: boolean;
  /** Draws the period before beside the columns (one more request). */
  compare?: boolean;
  domain?: [number | "auto" | "dataMin", number | "auto" | "dataMax"];
  className?: string;
}

/** A grouped stat of the global interval, one column (or point) per bucket. */
export function IntervalLineCard<R extends { _id: DateId | null }>({
  title,
  description,
  queryKey,
  fetch,
  value,
  valueFormat,
  valueLabel,
  yFormat,
  doNotFill,
  compare,
  domain,
  className,
}: Props<R>) {
  const { t } = useTranslation("charts");
  const [marked, setMarked] = useState(false);
  const q = useIntervalQuery([queryKey, "per"], (i) => fetch(i));
  const rows = q.data ?? [];
  // Grouped by "all" (no date key) cannot be plotted over time.
  const ungrouped = rows.length > 0 && rows[0]?._id == null;
  const points = rows.flatMap((r) => {
    const v = value(r);
    return v === null ? [] : [{ _id: r._id, value: v }];
  });
  const data = ungrouped
    ? []
    : buildXYData(points, q.interval.start, q.interval.end, doNotFill);
  const hasValue = data.some((d) => d.y !== 0);
  const previous = usePreviousColumns(
    data,
    queryKey,
    fetch,
    value,
    Boolean(compare) && !doNotFill,
  );
  const average = doNotFill ? null : averageOf(data);

  return (
    <ChartCard
      title={title}
      description={description}
      className={className}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      footer={
        !doNotFill && hasValue && !q.error ? (
          <SeriesKey
            items={seriesKey(
              data,
              valueLabel,
              previous,
              average,
              valueFormat,
              marked,
            )}
          />
        ) : undefined
      }
      empty={
        !q.isLoading && !q.error && (data.length === 0 || !hasValue) ? (
          <EmptyState title={t("noData")}>
            {ungrouped ? t("noHistory") : t("intervalLine.empty")}
          </EmptyState>
        ) : undefined
      }
      table={{
        columns: [
          t("columns.period"),
          valueLabel,
          ...(previous.length > 0 ? [t("series.previous")] : []),
        ],
        rows: data.map((d, i) => [
          formatBucketLong(d.date, d.precision),
          valueFormat(d.y),
          ...(previous.length > 0
            ? [previous[i] ? valueFormat(previous[i].y) : ""]
            : []),
        ]),
      }}
    >
      <TimeSeriesChart
        data={data}
        valueFormat={valueFormat}
        valueLabel={valueLabel}
        yFormat={yFormat}
        domain={domain}
        points={doNotFill}
        previous={previous}
        average={average}
        onMarked={setMarked}
      />
    </ChartCard>
  );
}
