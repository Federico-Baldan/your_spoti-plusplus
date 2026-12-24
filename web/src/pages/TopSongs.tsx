import { ListPlus } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, PAGE_SIZE } from "@/api/endpoints";
import type { TopSong } from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { AlbumLink, ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import {
  SelectableTrackList,
  TrackOptions,
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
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
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { DEFAULT_PLAYLIST_NB, usePlaylist } from "@/context/playlist-context";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import { intervalToDisplay } from "@/lib/date";
import { formatDuration, formatTrackLength } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import { cn } from "@/lib/utils";

const GRID =
  "grid-cols-[1.75rem_48px_minmax(0,1fr)_auto_2.75rem] min-[56.25rem]:grid-cols-[2rem_64px_minmax(0,2fr)_minmax(0,1.4fr)_3.5rem_5.5rem_7rem_minmax(7rem,1fr)_2.75rem_2.75rem]";

export default function TopSongs() {
  const { t } = useTranslation("stats");
  const { interval, user, guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const key = intervalKey(interval);
  const list = useInfiniteList<TopSong>(
    ["top-songs", key, user?.settings.metricUsed],
    (offset) => api.topSongs(interval.start, interval.end, PAGE_SIZE, offset),
  );
  const selection = useTrackSelection(
    list.items.map((i) => i.track.id),
    key,
  );

  const createPlaylist = () =>
    openPlaylist(
      {
        type: "top",
        nb: DEFAULT_PLAYLIST_NB,
        interval: {
          start: interval.start.getTime(),
          end: interval.end.getTime(),
        },
      },
      {
        suggestedName: t("topSongs.playlistName", {
          interval: intervalToDisplay(interval.start, interval.end),
        }),
      },
    );

  return (
    <>
      <PageHeader
        title={t("topSongs.title")}
        subtitle={t("topSongs.subtitle")}
        story
        actions={
          !guest && list.items.length > 0 ? (
            <Button variant="outline" onClick={createPlaylist}>
              <ListPlus className="size-4" aria-hidden />
              {t("createPlaylist")}
            </Button>
          ) : undefined
        }
      />
      <TopListShell
        isLoading={list.isLoading}
        error={list.error}
        retry={() => void list.refetch()}
        isEmpty={list.items.length === 0}
        emptyTitle={t("topSongs.empty")}
        hasMore={list.hasMore}
        isFetchingMore={list.isFetchingMore}
        moreError={list.moreError}
        loadMore={list.loadMore}
      >
        <p className="text-meta text-muted-foreground mb-3">
          {t("topSongs.selectionHint")}
        </p>
        <SelectableTrackList
          label={t("topSongs.title")}
          selection={selection}
          className="border-rule border-t-2 pt-3"
          header={
            <TopHeader className={GRID}>
              <ColumnHeader>#</ColumnHeader>
              <ColumnHeader>
                <span className="sr-only">{t("columns.cover")}</span>
              </ColumnHeader>
              <ColumnHeader>{t("columns.title")}</ColumnHeader>
              <ColumnHeader>{t("columns.album")}</ColumnHeader>
              <ColumnHeader className="text-right">
                {t("columns.duration")}
              </ColumnHeader>
              <ColumnHeader className="text-right">
                {t("columns.listened")}
              </ColumnHeader>
              <ColumnHeader className="text-right">
                {t("columns.totalTime")}
              </ColumnHeader>
              <ColumnHeader>{t("columns.share")}</ColumnHeader>
              <ColumnHeader>
                <span className="sr-only">{t("columns.play")}</span>
              </ColumnHeader>
              <ColumnHeader>
                <span className="sr-only">{t("columns.options")}</span>
              </ColumnHeader>
            </TopHeader>
          }
        >
          {list.items.map((item, index) => (
            <div
              key={item.track.id}
              role="row"
              {...selection.rowProps(index)}
              className={cn(
                selectableRowClass(selection.isSelected(index)),
                topRowClass,
                GRID,
              )}
            >
              <RankCell rank={index + 1} />
              <Cell className="flex justify-center">
                <SpotifyCover
                  item="track"
                  id={item.track.id}
                  name={item.track.name}
                  images={item.album?.images}
                  size={index < 3 ? 64 : 40}
                  className="max-[56.249rem]:size-12!"
                />
              </Cell>
              <Cell>
                <span className="text-ui line-clamp-2 font-semibold break-words min-[56.25rem]:block min-[56.25rem]:truncate">
                  <TrackLink track={item.track} />
                </span>
                <span className="text-meta text-muted-foreground block truncate">
                  {item.artist && <ArtistLink artist={item.artist} />}
                </span>
                <span className="text-meta text-muted-foreground tabular block min-[56.25rem]:hidden">
                  {formatDuration(item.duration_ms)}
                </span>
              </Cell>
              <Cell className={cn("text-meta truncate", wide)}>
                {item.album && <AlbumLink album={item.album} />}
              </Cell>
              <Cell
                className={cn(
                  "tabular text-meta text-muted-foreground text-right",
                  wide,
                )}
              >
                {formatTrackLength(item.track.duration_ms)}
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
              <Cell className={wide}>
                <PlayButton trackId={item.track.id} name={item.track.name} />
              </Cell>
              <Cell>
                <TrackOptions track={item.track} artistId={item.artist?.id} />
              </Cell>
            </div>
          ))}
        </SelectableTrackList>
      </TopListShell>
    </>
  );
}
