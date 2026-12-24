import { useState } from "react";
import { Timer } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { Session } from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { RankRow } from "@/components/RankRow";
import { ShareLine } from "@/components/ShareLine";
import { ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion";
import { useAlbums, useArtists } from "@/hooks/use-entities";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { DateFormatter } from "@/lib/date";
import { formatSpan } from "@/lib/format";
import { cn } from "@/lib/utils";

interface SessionView {
  key: string;
  start: Date;
  end: Date;
  /** Songs of the session, also those not listed in plays. */
  count: number;
  plays: Session["distanceToLast"]["distance"][number]["info"][];
  tracks: Session["full_tracks"];
}

function toView(s: Session): SessionView | null {
  const plays = s.distanceToLast.distance.map((d) => d.info);
  const first = plays[0];
  if (!first) return null;
  return {
    key: plays.map((p) => p._id ?? p.played_at).join(","),
    start: new Date(first.played_at),
    end: new Date(s.end),
    count: s.playCount,
    plays,
    tracks: s.full_tracks ?? {},
  };
}

export default function Sessions() {
  const { t } = useTranslation("stats");
  const q = useIntervalQuery(["sessions"], (i) => api.sessions(i.start, i.end));
  const sessions = (q.data ?? [])
    .map(toView)
    .filter((s): s is SessionView => s !== null);

  const [open, setOpen] = useState<string[]>([]);
  // Covers and artist names only for opened sessions (keeps the id lists short).
  const opened = sessions.filter((s) => open.includes(s.key));
  const albumIds = opened
    .flatMap((s) => s.plays.map((p) => s.tracks[p.id]?.album ?? p.albumId))
    .filter(Boolean);
  const artistIds = opened
    .flatMap((s) => s.plays.map((p) => p.primaryArtistId))
    .filter(Boolean);
  const { albums } = useAlbums(albumIds);
  const { artists } = useArtists(artistIds);

  const longest = Math.max(
    1,
    ...sessions.map((s) => s.end.getTime() - s.start.getTime()),
  );

  return (
    <>
      <PageHeader
        title={t("sessions.title")}
        subtitle={t("sessions.subtitle")}
      />
      <Section title={t("sessions.panelTitle")}>
        {q.isLoading ? (
          <LoadingRows rows={5} label={t("sessions.loading")} />
        ) : q.error ? (
          <ErrorState error={q.error} retry={q.refetch} />
        ) : sessions.length === 0 ? (
          <EmptyState
            icon={<Timer className="size-6" />}
            title={t("sessions.emptyTitle")}
          >
            {t("sessions.empty")}
          </EmptyState>
        ) : (
          <Accordion
            type="multiple"
            value={open}
            onValueChange={setOpen}
            className={cn("transition-opacity", q.stale && "opacity-50")}
          >
            {sessions.map((s, index) => {
              const length = s.end.getTime() - s.start.getTime();
              return (
                <AccordionItem key={s.key} value={s.key}>
                  <AccordionTrigger className="py-3">
                    <span className="grid min-w-0 flex-1 grid-cols-[1.75rem_minmax(0,1fr)_auto] items-center gap-x-3">
                      <span className="figure text-figure text-muted-foreground">
                        {index + 1}
                      </span>
                      <span className="min-w-0">
                        <span className="text-ui block font-semibold">
                          {DateFormatter.listenedAt(s.start)}
                        </span>
                        <span className="text-meta text-muted-foreground block font-normal">
                          {t("sessions.songCount", { count: s.count })}
                        </span>
                        <ShareLine share={length / longest} />
                      </span>
                      <span className="figure text-figure w-24 text-right whitespace-nowrap">
                        {formatSpan(s.start, s.end)}
                      </span>
                    </span>
                  </AccordionTrigger>
                  <AccordionContent>
                    <ol className="sm:pl-11">
                      {s.plays.map((p, i) => {
                        const track = s.tracks[p.id];
                        const album = albums[track?.album ?? p.albumId];
                        const artist = artists[p.primaryArtistId];
                        return (
                          <RankRow
                            key={p._id ?? `${p.played_at}-${i}`}
                            rank={i + 1}
                            cover={
                              <SpotifyCover
                                item="track"
                                id={p.id}
                                name={track?.name ?? t("sessions.unknownSong")}
                                images={album?.images}
                                size={40}
                              />
                            }
                            title={
                              track ? (
                                <TrackLink track={track} />
                              ) : (
                                <span className="text-muted-foreground">
                                  {t("sessions.unknownSong")}
                                </span>
                              )
                            }
                            meta={
                              <>
                                <span className="tabular">
                                  {DateFormatter.hour(new Date(p.played_at))}
                                </span>
                                {artist && (
                                  <>
                                    {" · "}
                                    <ArtistLink artist={artist} />
                                  </>
                                )}
                              </>
                            }
                            actions={
                              <>
                                <PlayButton
                                  trackId={p.id}
                                  name={track?.name}
                                  className="max-sm:hidden"
                                />
                                {track && (
                                  <TrackOptions
                                    track={track}
                                    artistId={p.primaryArtistId}
                                  />
                                )}
                              </>
                            }
                          />
                        );
                      })}
                    </ol>
                    {s.count > s.plays.length && (
                      <p className="text-meta text-muted-foreground pt-3 sm:pl-11">
                        {t("sessions.truncated", {
                          shown: s.plays.length,
                          total: s.count,
                        })}
                      </p>
                    )}
                  </AccordionContent>
                </AccordionItem>
              );
            })}
          </Accordion>
        )}
      </Section>
    </>
  );
}
