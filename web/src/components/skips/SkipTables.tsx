import { Fragment, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import type {
  EstimatedSkip,
  HistorySkipSong,
  LightAlbum,
  LightArtist,
  LightTrack,
  SkipSong,
} from "@/api/types";
import { Cover, PlayButton, SpotifyCover } from "@/components/Cover";
import { Ledger } from "@/components/Ledger";
import { ArtistLink, TrackLink } from "@/components/Links";
import { relativeTime, DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";
import { formatListened } from "@/lib/skips";
import { formatSourceSkips, sourceDetailHref, sourceName } from "@/lib/sources";
import { cn } from "@/lib/utils";
import { RateMeter } from "./RateMeter";

function SongCell({
  rank,
  track,
  album,
  artist,
  fallbackName,
  fallbackArtist,
  extra,
}: {
  rank: number;
  track: LightTrack | null;
  album: LightAlbum | null;
  artist: LightArtist | null;
  /** shown when the song is not in the catalogue (data export) */
  fallbackName?: string;
  fallbackArtist?: string;
  /** small extra line under the artist */
  extra?: ReactNode;
}) {
  const { t } = useTranslation("skips");
  return (
    <div className="flex min-w-0 items-center gap-3">
      <span className="figure text-figure text-muted-foreground w-7 shrink-0">
        {rank}
      </span>
      {track ? (
        <SpotifyCover
          item="track"
          id={track.id}
          name={track.name}
          images={album?.images}
          size={40}
        />
      ) : (
        <Cover images={album?.images} size={40} kind="album" />
      )}
      <div className="min-w-0 flex-1">
        {track ? (
          <span className="text-ui block truncate font-semibold">
            <TrackLink track={track} />
          </span>
        ) : (
          <span
            className={cn(
              "text-ui block truncate font-semibold",
              !fallbackName && "text-muted-foreground",
            )}
          >
            {fallbackName || t("table.unknownSong")}
          </span>
        )}
        {artist ? (
          <span className="text-meta text-muted-foreground block truncate">
            <ArtistLink artist={artist} />
          </span>
        ) : (
          fallbackArtist && (
            <span className="text-meta text-muted-foreground block truncate">
              {fallbackArtist}
            </span>
          )
        )}
        {extra}
      </div>
      {track && <PlayButton trackId={track.id} name={track.name} />}
    </div>
  );
}

const rowKey = (s: { track: LightTrack | null }, i: number) =>
  s.track?.id ?? `row-${i}`;

/** Measured skips per song (skip tracker). */
export function MeasuredTable({ songs }: { songs: SkipSong[] }) {
  const { t } = useTranslation("skips");
  return (
    <Ledger
      label={t("table.measuredLabel")}
      rows={songs}
      rowKey={rowKey}
      leadLabel={t("table.song")}
      lead={(s, i) => (
        <SongCell
          rank={i + 1}
          track={s.track}
          album={s.album}
          artist={s.artist}
          extra={
            s.sources &&
            formatSourceSkips(s.sources) && (
              <span
                className="text-meta text-muted-foreground block truncate"
                title={t("table.perSource", {
                  sources: formatSourceSkips(s.sources),
                })}
              >
                {s.sources
                  .filter((src) => src.events > 0)
                  .map((src, j) => (
                    <Fragment key={`${src.uri}-${j}`}>
                      {j > 0 && " · "}
                      <Link
                        to={sourceDetailHref(src.uri)}
                        className="hover:text-foreground underline underline-offset-4"
                      >
                        {sourceName(src)} {src.skips}/{src.events}
                      </Link>
                    </Fragment>
                  ))}
              </span>
            )
          }
        />
      )}
      columns={[
        {
          key: "plays",
          label: t("table.plays"),
          align: "right",
          width: "5.5rem",
          cell: (s) => formatNumber(s.plays),
        },
        {
          key: "skips",
          label: t("table.skips"),
          align: "right",
          width: "4rem",
          cell: (s) => formatNumber(s.skips),
        },
        {
          key: "rate",
          label: t("table.skipRate"),
          align: "right",
          width: "9.5rem",
          cell: (s) => (
            <RateMeter
              rate={s.skipRate}
              label={t("table.rateOf", {
                name: s.track?.name ?? t("table.unknownSong"),
              })}
            />
          ),
        },
        {
          key: "avg",
          label: t("table.avgListened"),
          width: "minmax(7rem,11rem)",
          cell: (s) =>
            formatListened(
              s.avgListenedMs,
              s.track?.duration_ms ?? 0,
              s.avgListenedRatio,
            ),
        },
        {
          key: "last",
          label: t("table.lastSkipped"),
          width: "7.5rem",
          cell: (s) =>
            s.lastSkippedAt ? (
              <time
                dateTime={s.lastSkippedAt}
                title={DateFormatter.dateTime(new Date(s.lastSkippedAt))}
              >
                {relativeTime(new Date(s.lastSkippedAt))}
              </time>
            ) : (
              "–"
            ),
        },
      ]}
    />
  );
}

/** Songs that often ended early, estimated from gaps in the history. */
export function EstimatedTable({ items }: { items: EstimatedSkip[] }) {
  const { t } = useTranslation("skips");
  return (
    <Ledger
      label={t("table.estimatedLabel")}
      rows={items}
      rowKey={rowKey}
      leadLabel={t("table.song")}
      lead={(s, i) => (
        <SongCell
          rank={i + 1}
          track={s.track}
          album={s.album}
          artist={s.artist}
        />
      )}
      columns={[
        {
          key: "plays",
          label: t("table.plays"),
          align: "right",
          width: "5.5rem",
          cell: (s) => formatNumber(s.plays),
        },
        {
          key: "early",
          label: t("table.earlyEnds"),
          align: "right",
          width: "7rem",
          cell: (s) => formatNumber(s.earlyEnds),
        },
        {
          key: "share",
          label: t("table.share"),
          align: "right",
          width: "9.5rem",
          cell: (s) => (
            <RateMeter
              rate={s.rate}
              label={t("table.earlyRateOf", {
                name: s.track?.name ?? t("table.unknownSong"),
              })}
            />
          ),
        },
      ]}
    />
  );
}

/** Skips per song from the Spotify data export (also plays < 30 s), split into chosen vs passive. */
export function HistoryTable({ items }: { items: HistorySkipSong[] }) {
  const { t } = useTranslation("skips");
  const of = (skips: number, total: number) =>
    total > 0
      ? t("table.skippedOf", {
          skips: formatNumber(skips),
          total: formatNumber(total),
        })
      : "–";
  return (
    <Ledger
      label={t("table.historyLabel")}
      rows={items}
      rowKey={(s, i) => s.trackId || `row-${i}`}
      leadLabel={t("table.song")}
      lead={(s, i) => (
        <SongCell
          rank={i + 1}
          track={s.track}
          album={s.album}
          artist={s.artist}
          fallbackName={s.trackName}
          fallbackArtist={s.artistName}
        />
      )}
      columns={[
        {
          key: "entries",
          label: t("table.entries"),
          align: "right",
          width: "4.5rem",
          cell: (s) => formatNumber(s.entries),
        },
        {
          key: "skips",
          label: t("table.skips"),
          align: "right",
          width: "4rem",
          cell: (s) => formatNumber(s.skips),
        },
        {
          key: "rate",
          label: t("table.skipRate"),
          align: "right",
          width: "9.5rem",
          cell: (s) => (
            <RateMeter
              rate={s.skipRate}
              label={t("table.historyRateOf", {
                name: s.track?.name ?? s.trackName,
              })}
            />
          ),
        },
        {
          key: "chosen",
          label: t("history.chosen"),
          width: "8rem",
          cell: (s) => of(s.chosenSkips, s.chosen),
        },
        {
          key: "passive",
          label: t("history.passive"),
          width: "8rem",
          cell: (s) => of(s.passiveSkips, s.passive),
        },
      ]}
    />
  );
}
