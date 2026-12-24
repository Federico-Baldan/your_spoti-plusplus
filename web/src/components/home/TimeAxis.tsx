import { useState } from "react";
import { ChartColumn, Table2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { DataTable, SeriesKey } from "@/components/charts/chart-kit";
import { seriesKey } from "@/components/charts/series-key";
import { TimeSeriesChart } from "@/components/charts/TimeSeriesChart";
import { ErrorState } from "@/components/States";
import { Skeleton } from "@/components/ui/skeleton";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { usePreviousColumns } from "@/hooks/use-previous-columns";
import { formatAmount, formatDuration } from "@/lib/format";
import { buildXYData, formatBucketLong } from "@/lib/stats";
import { averageOf } from "@/lib/time-axis";

/** Listening time of the period, one column per bucket. */
export function TimeAxis() {
  const { t } = useTranslation("home");
  const { t: tc } = useTranslation("charts");
  const q = useIntervalQuery(["time-per", "per"], (i) =>
    api.timePer(i.start, i.end, i.timesplit),
  );
  const [showTable, setShowTable] = useState(false);
  const [marked, setMarked] = useState(false);
  const ms = buildXYData(
    (q.data ?? []).map((r) => ({ _id: r._id, value: r.count })),
    q.interval.start,
    q.interval.end,
  );
  const max = Math.max(0, ...ms.map((d) => d.y));
  // Hours once the tallest column is worth two of them, else minutes.
  const hours = max >= 2 * 3_600_000;
  const unit = hours ? 3_600_000 : 60_000;
  const data = ms.map((d) => ({ ...d, y: d.y / unit }));
  const unitName = hours ? t("timeline.hours") : t("timeline.minutes");
  const before = usePreviousColumns(
    ms,
    "time-per",
    (i) => api.timePer(i.start, i.end, i.timesplit),
    (r) => r.count,
  );
  const previous = before.map((p) => p && { ...p, y: p.y / unit });
  const average = averageOf(data);

  if (q.error) return <ErrorState error={q.error} retry={q.refetch} />;
  if (q.isLoading) return <Skeleton className="h-40 w-full md:h-56" />;
  if (max === 0)
    return (
      <p className="text-meta text-muted-foreground border-axis border-b pb-2">
        {t("timeline.none")}
      </p>
    );

  return (
    <figure aria-label={`${t("timeline.label")} (${unitName})`}>
      {showTable ? (
        <DataTable
          data={{
            columns: [
              tc("columns.period"),
              t("timeline.label"),
              ...(before.length > 0 ? [tc("series.previous")] : []),
            ],
            rows: ms.map((d, i) => [
              formatBucketLong(d.date, d.precision),
              formatDuration(d.y),
              ...(before.length > 0
                ? [before[i] ? formatDuration(before[i].y) : ""]
                : []),
            ]),
          }}
          maxHeight={224}
        />
      ) : (
        <div className={q.stale ? "h-48 opacity-50 md:h-64" : "h-48 md:h-64"}>
          <TimeSeriesChart
            data={data}
            previous={previous}
            average={average}
            hideYAxis
            yFormat={formatAmount}
            valueFormat={(v) => formatDuration(v * unit)}
            valueLabel={t("timeline.value")}
            onMarked={setMarked}
          />
        </div>
      )}
      <figcaption className="text-meta text-muted-foreground mt-2 flex flex-wrap items-center justify-between gap-x-4">
        <SeriesKey
          items={seriesKey(
            data,
            unitName,
            previous,
            average,
            formatAmount,
            marked,
          )}
        />
        <button
          type="button"
          onClick={() => setShowTable((s) => !s)}
          aria-pressed={showTable}
          className="hover:text-foreground hit-44 inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-md underline-offset-4 hover:underline"
        >
          {showTable ? (
            <ChartColumn className="size-4" aria-hidden />
          ) : (
            <Table2 className="size-4" aria-hidden />
          )}
          {showTable ? tc("chartCard.showChart") : tc("chartCard.showTable")}
        </button>
      </figcaption>
    </figure>
  );
}
