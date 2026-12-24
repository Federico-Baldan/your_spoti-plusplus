import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import { SpotifyCover } from "@/components/Cover";
import { ArtistLink } from "@/components/Links";
import { RankRow } from "@/components/RankRow";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatMinutes, formatNumber, formatPercent } from "@/lib/format";
import { percentOf } from "@/lib/stats";
import { cn } from "@/lib/utils";

const NB = 10;

/** Ranked horizontal bars of the top artists (top/artists), measured by metricUsed. */
export function BestArtistsList({ className }: { className?: string }) {
  const { t } = useTranslation("charts");
  const { user } = useApp();
  const metric = user?.settings.metricUsed ?? "number";
  const q = useIntervalQuery(["top-artists", NB], (i) =>
    api.topArtists(i.start, i.end, NB, 0),
  );
  const rows = q.data ?? [];
  const measure = (r: (typeof rows)[number]) =>
    metric === "number" ? r.count : r.duration_ms;
  const max = Math.max(1, ...rows.map(measure));
  const columns = [0, NB / 2].map((start) => ({
    start,
    rows: rows.slice(start, start + NB / 2),
  }));

  return (
    <Section
      title={t("bestArtists.title")}
      description={
        metric === "number" ? t("bestArtists.byCount") : t("bestArtists.byTime")
      }
      className={className}
    >
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : q.isLoading ? (
        <LoadingRows rows={8} />
      ) : rows.length === 0 ? (
        <EmptyState title={t("noData")}>{t("bestArtists.empty")}</EmptyState>
      ) : (
        <div
          className={cn(
            "grid grid-cols-[repeat(auto-fit,minmax(min(100%,26rem),1fr))] items-start gap-x-12 transition-opacity",
            q.stale && "opacity-50",
          )}
        >
          {columns.map((column) => (
            <ol key={column.start} start={column.start + 1}>
              {column.rows.map((r, at) => {
                const i = column.start + at;
                const share =
                  metric === "number"
                    ? percentOf(r.count, r.total_count)
                    : percentOf(r.duration_ms, r.total_duration_ms);
                return (
                  <RankRow
                    key={r.artist.id}
                    rank={i + 1}
                    share={measure(r) / max}
                    cover={
                      <SpotifyCover
                        item="artist"
                        id={r.artist.id}
                        name={r.artist.name}
                        images={r.artist.images}
                        size={40}
                        kind="artist"
                      />
                    }
                    title={<ArtistLink artist={r.artist} />}
                    value={
                      metric === "number"
                        ? formatNumber(r.count)
                        : formatMinutes(r.duration_ms)
                    }
                    valueNote={formatPercent(share, 1, 1)}
                  />
                );
              })}
            </ol>
          ))}
        </div>
      )}
    </Section>
  );
}
