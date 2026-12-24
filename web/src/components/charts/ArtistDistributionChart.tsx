import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { ArtistLink } from "@/components/Links";
import { EmptyState } from "@/components/States";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatNumber, formatRatio } from "@/lib/format";
import { bucketDays, timeRows } from "@/lib/rows";
import { ChartCard } from "./chart-kit";
import { RowChart } from "./RowChart";
import { timeTicks } from "./time-ticks";

// The same request as the ranking below: guests have few slots.
const RANKED = 10;

/**
 * The top artists over time, one row each: names and totals from the ranking,
 * the plays of each bucket from different_artists_per. Over long day periods
 * the buckets are months, because that answer lists every artist of each.
 */
export function ArtistDistributionChart({ className }: { className?: string }) {
  const { t } = useTranslation("charts");
  const { interval } = useApp();
  const split = bucketDays(interval);
  const top = useIntervalQuery(["top-artists", RANKED], (i) =>
    api.topArtists(i.start, i.end, RANKED, 0),
  );
  const per = useIntervalQuery(
    ["different-artists-per", split === interval.timesplit ? "per" : split],
    (i) => api.differentArtistsPer(i.start, i.end, bucketDays(i)),
  );
  const ungrouped = Boolean(per.data?.length) && per.data?.[0]?._id == null;
  const { rows, buckets, share } = timeRows(
    top.data ?? [],
    ungrouped ? [] : (per.data ?? []),
    per.interval.start,
    per.interval.end,
  );
  const axis = timeTicks(buckets);
  const loading = top.isLoading || per.isLoading;
  const error = top.error ?? per.error;
  const plays = (v: number) =>
    t("bestOfHour.plays", { count: v, value: formatNumber(v) });

  return (
    <ChartCard
      title={t("artistDistribution.title")}
      description={t("artistDistribution.description")}
      className={className}
      loading={loading}
      error={error}
      onRetry={() => {
        top.refetch();
        per.refetch();
      }}
      stale={top.stale || per.stale}
      empty={
        !loading && !error && (rows.length === 0 || buckets.length === 0) ? (
          <EmptyState title={t("noData")}>
            {ungrouped ? t("noHistory") : t("artistDistribution.empty")}
          </EmptyState>
        ) : undefined
      }
      table={{
        columns: [t("columns.period"), ...rows.map((r) => r.name)],
        rows: axis.buckets.map((b, i) => [
          b,
          ...rows.map((r) => formatNumber(r.values[i] ?? 0)),
        ]),
      }}
      fit
      footer={
        rows.length > 0 && (
          <p className="text-meta text-muted-foreground font-normal">
            {t("artistDistribution.share", {
              count: rows.length,
              percent: formatRatio(share, 0),
            })}
          </p>
        )
      }
      height={320}
    >
      <RowChart
        kind="columns"
        label={t("artistDistribution.title")}
        rows={rows.map((r) => ({
          ...r,
          label: r.name,
          name: <ArtistLink artist={{ id: r.id, name: r.name }} />,
        }))}
        buckets={axis.buckets}
        ticks={axis.ticks}
        format={plays}
      />
    </ChartCard>
  );
}
