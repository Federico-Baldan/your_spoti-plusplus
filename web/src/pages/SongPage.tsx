import { useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { Music2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, isNeverListened } from "@/api/endpoints";
import { SpotifyCover } from "@/components/Cover";
import { BestPeriodCard } from "@/components/entity/BestPeriodCard";
import { EntityHeader } from "@/components/entity/EntityHeader";
import { FirstLastCard } from "@/components/entity/FirstLastCard";
import { RankWidget } from "@/components/entity/RankWidget";
import { rankLabel } from "@/lib/rank";
import { Kpi, KpiRow } from "@/components/Kpi";
import { TrackLocalCard } from "@/components/entity/TrackLocalCard";
import { TrackSourcesCard } from "@/components/entity/TrackSourcesCard";
import { AlbumLink, ArtistLink, ArtistLinks } from "@/components/Links";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, PageLoading } from "@/components/States";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { DateFormatter, relativeTime } from "@/lib/date";
import { formatNumber, formatTrackLength } from "@/lib/format";

export default function SongPage() {
  const { t } = useTranslation("entity");
  const { id = "" } = useParams();
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const stats = useQuery({
    queryKey: ["track-stats", id],
    queryFn: () => api.trackStats(id),
    enabled: Boolean(id),
  });
  const rank = useQuery({
    queryKey: ["track-rank", id],
    queryFn: () => api.trackRank(id),
    enabled: Boolean(id),
  });
  const neighbourIds = [
    ...new Set(rank.data?.results.map((r) => r.id) ?? []),
  ].sort();
  const neighbours = useQuery({
    queryKey: ["tracks", neighbourIds],
    queryFn: () => api.tracks(neighbourIds),
    enabled: neighbourIds.length > 0,
    staleTime: 10 * 60_000,
  });

  if (stats.isLoading) return <PageLoading />;
  if (stats.error)
    return (
      <ErrorState error={stats.error} retry={() => void stats.refetch()} />
    );
  if (!stats.data || isNeverListened(stats.data)) {
    return <NeverListenedSong id={id} guest={guest} />;
  }

  const s = stats.data;
  const first = s.firstLast.first;
  const last = s.firstLast.last;

  return (
    <>
      <EntityHeader
        item="track"
        id={s.track.id}
        name={s.track.name}
        images={s.album.images}
        meta={
          <>
            <ArtistLink
              artist={s.artist}
              className="text-foreground font-semibold"
            />
            {" · "}
            <AlbumLink album={s.album} />
          </>
        }
        playlist={{
          label: t("addToPlaylist"),
          open: () =>
            openPlaylist(
              { type: "specific", songIds: [s.track.id] },
              { suggestedName: s.track.name },
            ),
        }}
      />

      <div className="grid gap-12">
        <KpiRow count={3}>
          <Kpi
            label={t("songPage.playCount")}
            value={formatNumber(s.total.count)}
            note={t("songPage.total", { count: s.total.count })}
          />
          <Kpi
            label={t("rank.title")}
            value={rankLabel(rank.data, s.track.id)}
            loading={rank.isLoading}
            note={t("songPage.rankDescription")}
          />
          <Kpi
            label={t("length")}
            value={formatTrackLength(s.track.duration_ms)}
          />
        </KpiRow>

        <FirstLastCard
          showTrack={false}
          first={{ playedAt: first.played_at, track: s.track }}
          last={{ playedAt: last.played_at, track: s.track }}
        />

        <div className="cols cols-2">
          <Section title={t("songPage.recentlyPlayed")}>
            {s.recentHistory.length === 0 ? (
              <p className="text-meta text-muted-foreground">
                {t("songPage.noEntries")}
              </p>
            ) : (
              <ol>
                {s.recentHistory.map((h, i) => {
                  const date = new Date(h.played_at);
                  return (
                    <li
                      key={h._id ?? `${h.played_at}-${i}`}
                      className="text-ui flex min-h-11 items-center justify-between gap-3 border-t py-1"
                    >
                      <time
                        dateTime={date.toISOString()}
                        className="tabular font-medium"
                      >
                        {DateFormatter.dateTime(date)}
                      </time>
                      <span className="text-meta text-muted-foreground truncate">
                        {relativeTime(date)}
                      </span>
                    </li>
                  );
                })}
              </ol>
            )}
          </Section>
          <RankWidget
            description={t("songPage.rankDescription")}
            currentId={s.track.id}
            rank={rank.data}
            loading={rank.isLoading}
            error={rank.error}
            retry={() => void rank.refetch()}
            resolve={(tid) => {
              const t =
                neighbours.data?.find((x) => x.id === tid) ??
                (tid === s.track.id ? s.track : undefined);
              return t ? { name: t.name, href: `/song/${t.id}` } : undefined;
            }}
          />
        </div>

        <div className="cols cols-2">
          <BestPeriodCard periods={s.bestPeriod} />
          <Section title={t("context")}>
            <dl>
              <div className="flex min-h-14 items-center gap-3 border-t py-2">
                <SpotifyCover
                  item="artist"
                  id={s.artist.id}
                  name={s.artist.name}
                  images={s.artist.images}
                  size={40}
                  kind="artist"
                />
                <div className="min-w-0">
                  <dt className="text-meta text-muted-foreground">
                    {t("common:entities.artist", { count: 1 })}
                  </dt>
                  <dd className="text-ui truncate font-semibold">
                    <ArtistLink artist={s.artist} />
                  </dd>
                </div>
              </div>
              <div className="flex min-h-14 items-center gap-3 border-t py-2">
                <SpotifyCover
                  item="album"
                  id={s.album.id}
                  name={s.album.name}
                  images={s.album.images}
                  size={40}
                />
                <div className="min-w-0">
                  <dt className="text-meta text-muted-foreground">
                    {t("common:entities.album", { count: 1 })}
                  </dt>
                  <dd className="text-ui truncate font-semibold">
                    <AlbumLink album={s.album} />
                  </dd>
                </div>
              </div>
            </dl>
          </Section>
        </div>

        <TrackSourcesCard trackId={s.track.id} />
        {!guest && <TrackLocalCard trackId={s.track.id} />}
      </div>
    </>
  );
}

/**
 * Song without plays (e.g. linked from the cleanup or a backup): header with
 * cover, artists and album, so it is clear which song it is.
 */
function NeverListenedSong({ id, guest }: { id: string; guest: boolean }) {
  const { t: tr } = useTranslation("entity");
  const { openPlaylist } = usePlaylist();
  const track = useQuery({
    queryKey: ["tracks", [id]],
    queryFn: () => api.tracks([id]),
  });
  const t = track.data?.[0];
  const album = useQuery({
    queryKey: ["albums", [t?.album]],
    queryFn: () => api.albums([t!.album]),
    enabled: Boolean(t?.album),
  });
  const artists = useQuery({
    queryKey: ["artists", t?.artists],
    queryFn: () => api.artists(t!.artists),
    enabled: Boolean(t?.artists.length),
  });
  const al = album.data?.[0];

  if (track.isLoading) return <PageLoading />;
  return (
    <>
      {t && (
        <EntityHeader
          item="track"
          id={t.id}
          name={t.name}
          images={al?.images}
          playlist={{
            label: tr("addToPlaylist"),
            open: () =>
              openPlaylist(
                { type: "specific", songIds: [t.id] },
                { suggestedName: t.name },
              ),
          }}
          meta={
            <>
              {artists.data && artists.data.length > 0 && (
                <ArtistLinks
                  artists={artists.data}
                  className="text-foreground font-semibold"
                />
              )}
              {al && (
                <>
                  {" · "}
                  <AlbumLink album={al} />
                </>
              )}
              <span className="tabular">
                {" · "}
                {formatTrackLength(t.duration_ms)}
              </span>
            </>
          }
        />
      )}
      <div className="grid gap-12">
        <Section>
          <EmptyState
            icon={<Music2 className="size-6" />}
            title={tr("songPage.neverListenedTitle")}
          >
            {tr("songPage.neverListened")}
          </EmptyState>
        </Section>
        {!guest && t && <TrackLocalCard trackId={t.id} />}
      </div>
    </>
  );
}
