import { ErrorState } from "@/components/States";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { ArtistDistributionChart } from "@/components/charts/ArtistDistributionChart";
import { BestArtistsList } from "@/components/charts/BestArtistsList";
import { BestOfHourChart } from "@/components/charts/BestOfHourChart";
import { IntervalLineCard } from "@/components/charts/IntervalLineCard";
import { ListeningByHour } from "@/components/home/ListeningByHour";
import { TrendTile } from "@/components/charts/TrendTile";
import { Kpi, KpiRow } from "@/components/Kpi";
import { PageHeader } from "@/components/PageHeader";
import { useApp } from "@/context/app-context";
import { usePeriodTotals } from "@/hooks/use-period-totals";
import { formatDuration, formatNumber, numberLocale } from "@/lib/format";
import { bucketDays, weightedMean } from "@/lib/rows";
import { formatFractionalYear, getPercentMore, msToMinutes } from "@/lib/stats";
import { averageOf } from "@/lib/time-axis";

type Tab = "time" | "plays" | "songs" | "artists";

export default function AllStats() {
  const { t } = useTranslation("home");
  return (
    <>
      <PageHeader
        title={t("allStats.title")}
        subtitle={t("allStats.subtitle")}
        story
      />
      <div className="grid gap-12">
        <Totals />
        <div className="cols cols-2">
          <ListeningByHour />
          <BestOfHourChart />
        </div>
        <ArtistDistributionChart />
        <BestArtistsList />
        <Trends />
      </div>
    </>
  );
}

/** The three figures that barely move, side by side. */
function Trends() {
  const { t } = useTranslation("home");
  const { interval } = useApp();
  // different_artists_per lists every artist of each bucket.
  const split = bucketDays(interval);
  const twoDecimals = new Intl.NumberFormat(numberLocale(), {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return (
    <div className="cols cols-3">
      <TrendTile
        title={t("allStats.differentArtists.title")}
        description={t(`allStats.differentArtists.average.${split}`)}
        queryKey={[
          "different-artists-per",
          split === interval.timesplit ? "per" : split,
        ]}
        fetch={(i) => api.differentArtistsPer(i.start, i.end, bucketDays(i))}
        value={(r) => r.differents}
        figure={(_, points) => averageOf(points)}
        format={(v) => formatNumber(Math.round(v))}
      />
      <TrendTile
        title={t("allStats.albumYear.title")}
        description={t("allStats.albumYear.description")}
        queryKey={["album-date-ratio", "per"]}
        fetch={(i) => api.albumDateRatio(i.start, i.end, i.timesplit)}
        value={(r) => (r.count > 0 ? r.totalYear : null)}
        figure={(rows) => weightedMean(rows, (r) => r.totalYear)}
        format={formatFractionalYear}
        doNotFill
      />
      <TrendTile
        title={t("allStats.artistsPerSong.title")}
        description={t("allStats.artistsPerSong.description")}
        queryKey={["feat-ratio", "per"]}
        fetch={(i) => api.featRatio(i.start, i.end, i.timesplit)}
        value={(r) => (r.count > 0 ? r.average : null)}
        figure={(rows) => weightedMean(rows, (r) => r.average)}
        format={(v) => twoDecimals.format(v)}
        doNotFill
      />
    </div>
  );
}

/** The figures of the period; each one switches the chart below. */
function Totals() {
  const { t } = useTranslation("home");
  const { intervalDetail } = useApp();
  const totals = usePeriodTotals();
  const [tab, setTab] = useState<Tab>("time");
  // "All time" has nothing before it.
  const compare = intervalDetail.type !== "userbased" && totals.msBefore > 0;
  const unknown: Record<Tab, boolean> = {
    time: totals.failed.time,
    plays: totals.failed.songs,
    songs: totals.failed.songs,
    artists: totals.failed.artists,
  };
  const tile = (key: Tab, value: string, now?: number, before?: number) => (
    <Kpi
      label={t(`allStats.kpi.${key}`)}
      value={unknown[key] ? "–" : value}
      loading={totals.loading}
      delta={
        compare && !unknown[key] && now !== undefined && before !== undefined
          ? getPercentMore(before, now)
          : undefined
      }
      selected={tab === key}
      onSelect={() => setTab(key)}
    />
  );
  const card = { className: "border-t-0" };
  return (
    <div>
      {totals.error != null && (
        <ErrorState error={totals.error} retry={totals.retry} />
      )}
      <KpiRow count={4} role="tablist" aria-label={t("allStats.kpi.label")}>
        {tile("time", formatDuration(totals.ms), totals.ms, totals.msBefore)}
        {tile(
          "plays",
          formatNumber(totals.plays),
          totals.plays,
          totals.playsBefore,
        )}
        {tile("songs", formatNumber(totals.songs))}
        {tile(
          "artists",
          formatNumber(totals.artists),
          totals.artists,
          totals.artistsBefore,
        )}
      </KpiRow>
      <div role="tabpanel" aria-label={t(`allStats.kpi.${tab}`)}>
        {tab === "time" && (
          <IntervalLineCard
            {...card}
            title={t("allStats.time.title")}
            compare
            description={t("allStats.time.description")}
            queryKey="time-per"
            fetch={(i) => api.timePer(i.start, i.end, i.timesplit)}
            value={(r) => msToMinutes(r.count)}
            valueFormat={formatNumber}
            valueLabel={t("allStats.time.valueLabel")}
          />
        )}
        {tab === "plays" && (
          <IntervalLineCard
            {...card}
            title={t("allStats.songs.title")}
            compare
            description={t("allStats.songs.description")}
            queryKey="songs-per"
            fetch={(i) => api.songsPer(i.start, i.end, i.timesplit)}
            value={(r) => r.count}
            valueFormat={formatNumber}
            valueLabel={t("allStats.songs.valueLabel")}
          />
        )}
        {tab === "songs" && (
          <IntervalLineCard
            {...card}
            title={t("allStats.differentSongs.title")}
            compare
            description={t("allStats.differentSongs.description")}
            queryKey="songs-per"
            fetch={(i) => api.songsPer(i.start, i.end, i.timesplit)}
            value={(r) => r.differents ?? 0}
            valueFormat={formatNumber}
            valueLabel={t("allStats.differentSongs.valueLabel")}
          />
        )}
        {tab === "artists" && (
          <IntervalLineCard
            {...card}
            title={t("allStats.differentArtists.title")}
            description={t("allStats.differentArtists.description")}
            queryKey="different-artists-per"
            fetch={(i) =>
              api.differentArtistsPer(i.start, i.end, bucketDays(i))
            }
            value={(r) => r.differents}
            valueFormat={formatNumber}
            valueLabel={t("allStats.differentArtists.valueLabel")}
          />
        )}
      </div>
    </div>
  );
}
