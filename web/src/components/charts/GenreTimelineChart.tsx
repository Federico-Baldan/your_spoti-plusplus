import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { EmptyState } from "@/components/States";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatDuration, formatNumber } from "@/lib/format";
import { genreRows } from "@/lib/rows";
import { ChartCard } from "./chart-kit";
import { RowChart } from "./RowChart";
import { timeTicks } from "./time-ticks";

/**
 * The leading genres per time bucket, one row each on a shared scale. Never
 * stacked: a play counts in several genres.
 */
export function GenreTimelineChart() {
  const { t } = useTranslation("genres");
  const { t: tc } = useTranslation("charts");
  const { user } = useApp();
  const byDuration = user?.settings.metricUsed === "duration";
  const q = useIntervalQuery(["genres", "timeline"], (i) =>
    api.genreTimeline(i.start, i.end, i.timesplit),
  );
  const { rows, buckets } = genreRows(
    q.data ?? [],
    q.interval.start,
    q.interval.end,
  );
  const axis = timeTicks(buckets);
  // The server counts plays or listening time, like the ranking above.
  const amount = (v: number) =>
    byDuration ? formatDuration(v) : formatNumber(v);
  const format = (v: number) =>
    byDuration
      ? formatDuration(v)
      : tc("bestOfHour.plays", { count: v, value: formatNumber(v) });

  return (
    <ChartCard
      title={t("timeline.title")}
      description={t("timeline.description")}
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      empty={
        !q.isLoading && !q.error && rows.length === 0 ? (
          <EmptyState title={t("timeline.empty")} />
        ) : undefined
      }
      table={{
        columns: [tc("columns.period"), ...rows.map((r) => r.name)],
        rows: axis.buckets.map((b, i) => [
          b,
          ...rows.map((r) => amount(r.values[i] ?? 0)),
        ]),
      }}
      fit
      height={360}
    >
      <RowChart
        kind="area"
        label={t("timeline.title")}
        rows={rows.map((r) => ({ ...r, label: r.name }))}
        buckets={axis.buckets}
        ticks={axis.ticks}
        format={format}
        formatTotal={amount}
      />
    </ChartCard>
  );
}
