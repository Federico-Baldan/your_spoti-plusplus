import { useTranslation } from "react-i18next";
import { api, PAGE_SIZE } from "@/api/endpoints";
import type { TopArtist } from "@/api/types";
import { SpotifyCover } from "@/components/Cover";
import { ArtistLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import {
  Cell,
  ColumnHeader,
  CountCell,
  DurationShare,
  RankCell,
  ShareCell,
  TopHeader,
  topRowClass,
  wide,
} from "@/components/tops/TopCells";
import { TopListShell } from "@/components/tops/TopListShell";
import { useApp } from "@/context/app-context";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import { formatNumber } from "@/lib/format";
import { formatDuration } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import { cn } from "@/lib/utils";

const GRID =
  "grid-cols-[1.75rem_48px_minmax(0,1fr)_auto] min-[56.25rem]:grid-cols-[2rem_64px_minmax(0,1.6fr)_minmax(0,1.4fr)_5.5rem_7rem_minmax(7rem,1fr)]";

export default function TopArtists() {
  const { t } = useTranslation("stats");
  const { interval, user } = useApp();
  const list = useInfiniteList<TopArtist>(
    ["top-artists", intervalKey(interval), user?.settings.metricUsed],
    (offset) => api.topArtists(interval.start, interval.end, PAGE_SIZE, offset),
  );

  return (
    <>
      <PageHeader
        title={t("topArtists.title")}
        subtitle={t("topArtists.subtitle")}
        story
      />
      <TopListShell
        isLoading={list.isLoading}
        error={list.error}
        retry={() => void list.refetch()}
        isEmpty={list.items.length === 0}
        emptyTitle={t("topArtists.empty")}
        hasMore={list.hasMore}
        isFetchingMore={list.isFetchingMore}
        moreError={list.moreError}
        loadMore={list.loadMore}
      >
        <div
          role="grid"
          aria-readonly
          aria-label={t("topArtists.title")}
          className="border-rule border-t-2 pt-3"
        >
          <TopHeader className={GRID}>
            <ColumnHeader>#</ColumnHeader>
            <ColumnHeader>
              <span className="sr-only">{t("columns.image")}</span>
            </ColumnHeader>
            <ColumnHeader>{t("columns.artist")}</ColumnHeader>
            <ColumnHeader>{t("columns.genres")}</ColumnHeader>
            <ColumnHeader className="text-right">
              {t("columns.listened")}
            </ColumnHeader>
            <ColumnHeader className="text-right">
              {t("columns.totalTime")}
            </ColumnHeader>
            <ColumnHeader>{t("columns.share")}</ColumnHeader>
          </TopHeader>
          <div role="rowgroup">
            {list.items.map((item, index) => {
              return (
                <div
                  key={item.artist.id}
                  role="row"
                  className={cn(
                    "hover:bg-accent/50 border-t transition-colors",
                    topRowClass,
                    GRID,
                  )}
                >
                  <RankCell rank={index + 1} />
                  <Cell className="flex justify-center">
                    <SpotifyCover
                      item="artist"
                      id={item.artist.id}
                      name={item.artist.name}
                      images={item.artist.images}
                      size={index < 3 ? 64 : 40}
                      kind="artist"
                      className="max-[56.249rem]:size-12!"
                    />
                  </Cell>
                  <Cell>
                    <span className="text-ui block truncate font-semibold">
                      <ArtistLink artist={item.artist} />
                    </span>
                    <span className="text-meta text-muted-foreground block truncate">
                      {t("topArtists.differentSongs", {
                        count: item.differents,
                        n: formatNumber(item.differents),
                      })}
                    </span>
                    <span className="text-meta text-muted-foreground tabular block min-[56.25rem]:hidden">
                      {formatDuration(item.duration_ms)}
                    </span>
                  </Cell>
                  <Cell
                    className={cn(
                      "text-meta text-muted-foreground truncate",
                      wide,
                    )}
                  >
                    <span title={item.artist.genres?.join(", ")}>
                      {item.artist.genres?.join(", ") || "–"}
                    </span>
                  </Cell>
                  <CountCell count={item.count} top={index < 3} />
                  <DurationShare
                    ms={item.duration_ms}
                    total={item.total_duration_ms}
                  />
                  <ShareCell
                    count={item.count}
                    total={item.total_count}
                    max={list.items[0]?.count ?? 0}
                  />
                </div>
              );
            })}
          </div>
        </div>
      </TopListShell>
    </>
  );
}
