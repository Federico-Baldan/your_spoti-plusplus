import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, PAGE_SIZE } from "@/api/endpoints";
import type { HistoryItem } from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { InfiniteSentinel } from "@/components/InfiniteSentinel";
import { AlbumLink, ArtistLinks, TrackLink } from "@/components/Links";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import {
  SelectableTrackList,
  TrackOptions,
  selectableRowClass,
  useTrackSelection,
} from "@/components/TrackSelection";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { useApp } from "@/context/app-context";
import { useInfiniteList } from "@/hooks/use-infinite-list";
import { DateFormatter } from "@/lib/date";
import { formatTrackLength } from "@/lib/format";
import { allTimeStart, intervalKey } from "@/lib/intervals";
import { isMacPlatform } from "@/lib/selection";
import { cn } from "@/lib/utils";

const COMPACT_GRID =
  "grid items-center gap-x-3 grid-cols-[40px_minmax(0,1fr)_2.75rem_2.75rem]";

const GRID =
  "grid items-center gap-x-3 grid-cols-[40px_minmax(0,1fr)_2.75rem] sm:grid-cols-[40px_minmax(0,1fr)_11rem_2.75rem_2.75rem] lg:grid-cols-[40px_minmax(0,1.3fr)_minmax(0,1fr)_3.5rem_11rem_2.75rem_2.75rem]";

interface HistoryProps {
  /** Fixed range instead of the global interval (no "Intervall folgen" switch), e.g. one calendar day. */
  fixedRange?: { start: Date; end: Date };
  title?: string;
  description?: string;
  /** Narrow column: no album, duration and time columns. */
  compact?: boolean;
}

/** Listening history (gethistory), 20 per page, multi-select and "Zur Playlist hinzufügen". */
export function History({
  fixedRange,
  title,
  description,
  compact,
}: HistoryProps = {}) {
  const { t } = useTranslation("components");
  const { interval, user } = useApp();
  const [follow, setFollow] = useState(true);
  const switchId = useId();
  // Not following: everything from the first listen until now (fixed at mount).
  const [allEnd] = useState(() => new Date());
  const allStart = allTimeStart(user?.firstListenedAt, allEnd);
  const range =
    fixedRange ?? (follow ? interval : { start: allStart, end: allEnd });
  const key = fixedRange
    ? `fixed-${intervalKey(fixedRange)}`
    : follow
      ? intervalKey(interval)
      : `all-${intervalKey({ start: allStart, end: allEnd })}`;

  const list = useInfiniteList<HistoryItem>(["history", key], (offset) =>
    api.history(range.start, range.end, PAGE_SIZE, offset),
  );
  const selection = useTrackSelection(
    list.items.map((i) => i.track.id),
    key,
  );
  const mod = isMacPlatform() ? "⌘" : t("common:keys.ctrl");

  return (
    <Section
      id="history"
      title={title ?? t("history.title")}
      description={description ?? t("history.description", { mod })}
      actions={
        fixedRange ? undefined : (
          <div className="flex items-center gap-2">
            <Switch
              id={switchId}
              checked={follow}
              onCheckedChange={setFollow}
            />
            <Label htmlFor={switchId} className="whitespace-nowrap">
              {t("history.followInterval")}
            </Label>
          </div>
        )
      }
    >
      {list.isLoading && <LoadingRows label={t("history.loading")} />}
      {list.isError && !list.moreError && (
        <ErrorState error={list.error} retry={() => void list.refetch()} />
      )}
      {!list.isLoading && !list.isError && list.items.length === 0 && (
        <EmptyState title={t("history.emptyTitle")}>
          {fixedRange
            ? t("history.emptyDay")
            : follow
              ? t("history.emptyFollow")
              : t("history.emptyAll")}
        </EmptyState>
      )}
      {list.items.length > 0 && (
        <>
          <SelectableTrackList
            label={t("history.label")}
            selection={selection}
            header={
              compact ? undefined : (
                <div
                  role="row"
                  className={cn(
                    GRID,
                    "text-meta text-muted-foreground hidden pb-2 sm:grid",
                  )}
                >
                  {/* sr-only on the cell itself would take it out of the grid */}
                  <span role="columnheader">
                    <span className="sr-only">
                      {t("history.columns.cover")}
                    </span>
                  </span>
                  <span role="columnheader">{t("history.columns.title")}</span>
                  <span role="columnheader" className="hidden lg:block">
                    {t("history.columns.album")}
                  </span>
                  <span
                    role="columnheader"
                    className="hidden text-right lg:block"
                  >
                    {t("history.columns.duration")}
                  </span>
                  <span
                    role="columnheader"
                    className="hidden text-right sm:block"
                  >
                    {t("history.columns.listened")}
                  </span>
                  <span role="columnheader">
                    <span className="sr-only">{t("history.columns.play")}</span>
                  </span>
                  {/* sr-only on the cell itself would take it out of the grid */}
                  <span role="columnheader">
                    <span className="sr-only">
                      {t("history.columns.options")}
                    </span>
                  </span>
                </div>
              )
            }
          >
            {list.items.map((item, index) => (
              <HistoryRow
                key={`${item.played_at}-${index}`}
                item={item}
                rowProps={selection.rowProps(index)}
                selected={selection.isSelected(index)}
                compact={compact}
              />
            ))}
          </SelectableTrackList>
          <InfiniteSentinel
            onVisible={list.loadMore}
            loading={list.isFetchingMore}
            hasMore={list.hasMore}
            error={list.moreError}
          />
        </>
      )}
    </Section>
  );
}

function HistoryRow({
  item,
  rowProps,
  selected,
  compact,
}: {
  compact?: boolean;
  item: HistoryItem;
  rowProps: ReturnType<ReturnType<typeof useTrackSelection>["rowProps"]>;
  selected: boolean;
}) {
  const { track } = item;
  const album = track.full_album;
  const artists = track.full_artists ?? [];
  const playedAt = new Date(item.played_at);
  return (
    <div
      role="row"
      {...rowProps}
      className={cn(
        compact ? COMPACT_GRID : GRID,
        selectableRowClass(selected),
        "min-h-14 py-2",
      )}
    >
      <div role="gridcell">
        <SpotifyCover
          item="track"
          id={track.id}
          name={track.name}
          images={album?.images}
          size={40}
        />
      </div>
      <div role="gridcell" className="min-w-0">
        <span className="text-ui block truncate font-semibold">
          <TrackLink track={track} />
        </span>
        <div className="text-meta text-muted-foreground truncate">
          <ArtistLinks artists={artists} />
        </div>
        <div
          className={cn(
            "text-meta text-muted-foreground tabular truncate",
            !compact && "sm:hidden",
          )}
        >
          {DateFormatter.listenedAt(playedAt)}
        </div>
      </div>
      <div
        role="gridcell"
        className={cn(
          "text-meta text-muted-foreground hidden min-w-0 truncate",
          !compact && "lg:block",
        )}
      >
        {album && <AlbumLink album={album} />}
      </div>
      <div
        role="gridcell"
        className={cn(
          "text-meta text-muted-foreground tabular hidden text-right",
          !compact && "lg:block",
        )}
      >
        {formatTrackLength(track.duration_ms)}
      </div>
      <div
        role="gridcell"
        className={cn(
          "text-meta text-muted-foreground tabular hidden text-right",
          !compact && "sm:block",
        )}
      >
        <time dateTime={item.played_at}>
          {DateFormatter.listenedAt(playedAt)}
        </time>
      </div>
      <div role="gridcell" className={cn(!compact && "hidden sm:block")}>
        <PlayButton trackId={track.id} name={track.name} />
      </div>
      <div role="gridcell" className="flex justify-end">
        <TrackOptions track={track} artistId={artists[0]?.id} />
      </div>
    </div>
  );
}
