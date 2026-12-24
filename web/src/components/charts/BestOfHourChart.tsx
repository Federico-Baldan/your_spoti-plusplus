import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { HourRepartitionItem } from "@/api/types";
import { AlbumLink, ArtistLink, TrackLink } from "@/components/Links";
import { EmptyState } from "@/components/States";
import { Segmented } from "@/components/ui/segmented";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import type { Interval } from "@/lib/intervals";
import { hourRows } from "@/lib/rows";
import { ChartCard } from "./chart-kit";
import { RowChart } from "./RowChart";

type Kind = "artists" | "albums" | "songs";
type Item = HourRepartitionItem<{ name: string }>;

const KINDS: Kind[] = ["artists", "albums", "songs"];

const FETCH: Record<Kind, (i: Interval) => Promise<Item[]>> = {
  artists: (i) => api.bestArtistsOfHour(i.start, i.end),
  albums: (i) => api.bestAlbumsOfHour(i.start, i.end),
  songs: (i) => api.bestSongsOfHour(i.start, i.end),
};

const HOURS = Array.from({ length: 24 }, (_, h) => h);

/** Per hour of day, how often the top artists/albums/songs are played. */
export function BestOfHourChart({ className }: { className?: string }) {
  const { t } = useTranslation("charts");
  const [kind, setKind] = useState<Kind>("artists");
  const q = useIntervalQuery(["hour-repartition", kind], (i) => FETCH[kind](i));
  const rows = hourRows(q.data ?? [], t("unknown"));
  const hourLabel = (h: number) =>
    t("bestOfHour.hourRange", {
      from: DateFormatter.hourOfDay(h),
      to: DateFormatter.hourOfDay((h + 1) % 24),
    });
  const plays = (v: number) =>
    t("bestOfHour.plays", { count: v, value: formatNumber(v) });
  const link = (id: string, name: string) => {
    const item = { id, name };
    if (kind === "artists") return <ArtistLink artist={item} />;
    if (kind === "albums") return <AlbumLink album={item} />;
    return <TrackLink track={item} />;
  };

  return (
    <ChartCard
      title={t(`bestOfHour.titles.${kind}`)}
      description={t("bestOfHour.description")}
      className={className}
      actions={
        <Segmented<Kind>
          label={t("bestOfHour.chooseKind")}
          value={kind}
          onChange={setKind}
          options={KINDS.map((k) => ({
            value: k,
            label: t(`bestOfHour.kinds.${k}`),
          }))}
        />
      }
      loading={q.isLoading}
      error={q.error}
      onRetry={q.refetch}
      stale={q.stale}
      empty={
        !q.isLoading && !q.error && rows.length === 0 ? (
          <EmptyState title={t("noData")}>
            {t(`bestOfHour.empty.${kind}`)}
          </EmptyState>
        ) : undefined
      }
      table={{
        columns: [t("columns.time"), ...rows.map((r) => r.name)],
        rows: HOURS.map((h) => [
          hourLabel(h),
          ...rows.map((r) => formatNumber(r.values[h] ?? 0)),
        ]),
      }}
      fit
      footer={
        rows.length > 0 && (
          <p className="text-meta text-muted-foreground font-normal">
            {t("bestOfHour.note")}
          </p>
        )
      }
      height={320}
    >
      <RowChart
        kind="area"
        label={t(`bestOfHour.titles.${kind}`)}
        rows={rows.map((r) => ({
          ...r,
          label: r.name,
          name: link(r.id, r.name),
        }))}
        buckets={HOURS.map(hourLabel)}
        ticks={[0, 6, 12, 18].map((h) => ({
          at: h,
          text: String(h).padStart(2, "0"),
        }))}
        format={plays}
      />
    </ChartCard>
  );
}
