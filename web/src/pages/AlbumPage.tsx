import { useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { Disc3 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, isNeverListened } from "@/api/endpoints";
import { Cover, PlayButton, SpotifyCover } from "@/components/Cover";
import { EntityHeader } from "@/components/entity/EntityHeader";
import { FirstLastCard } from "@/components/entity/FirstLastCard";
import { RankWidget } from "@/components/entity/RankWidget";
import { rankLabel } from "@/lib/rank";
import { Kpi, KpiRow } from "@/components/Kpi";
import { OpenSpotify } from "@/components/OpenSpotify";
import { RankRow } from "@/components/RankRow";
import { ArtistLink, ArtistLinks, TrackLink } from "@/components/Links";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, PageLoading } from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { useAlbums } from "@/hooks/use-entities";
import { formatDuration, formatNumber } from "@/lib/format";

export default function AlbumPage() {
  const { t } = useTranslation("entity");
  const { id = "" } = useParams();
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const stats = useQuery({
    queryKey: ["album-stats", id],
    queryFn: () => api.albumStats(id),
    enabled: Boolean(id),
  });
  const rank = useQuery({
    queryKey: ["album-rank", id],
    queryFn: () => api.albumRank(id),
    enabled: Boolean(id),
  });
  const { albums: neighbours } = useAlbums(
    rank.data?.results.map((r) => r.id) ?? [],
  );

  if (stats.isLoading) return <PageLoading />;
  if (stats.error)
    return (
      <ErrorState error={stats.error} retry={() => void stats.refetch()} />
    );
  if (!stats.data || isNeverListened(stats.data)) {
    return (
      <Section>
        <EmptyState
          icon={<Disc3 className="size-6" />}
          title={t("albumPage.neverListenedTitle")}
          action={<OpenSpotify kind="album" id={id} />}
        >
          {t("albumPage.neverListened")}
        </EmptyState>
      </Section>
    );
  }

  const s = stats.data;
  const totalDuration = s.tracks.reduce(
    (a, t) => a + (t.track.duration_ms ?? 0),
    0,
  );
  const totalCount = s.tracks.reduce((a, t) => a + t.count, 0);
  const sorted = [...s.tracks].sort((a, b) => b.count - a.count);
  const primaryArtist = s.artists[0];
  const max = sorted[0]?.count ?? 0;

  return (
    <>
      <EntityHeader
        item="album"
        id={s.album.id}
        name={s.album.name}
        images={s.album.images}
        meta={
          s.artists.length > 0 ? (
            <ArtistLinks
              artists={s.artists}
              className="text-foreground font-semibold"
            />
          ) : undefined
        }
        playlist={{
          label: t("addToPlaylist"),
          open: () =>
            openPlaylist(
              { type: "specific", songIds: sorted.map((r) => r.track.id) },
              { suggestedName: s.album.name },
            ),
        }}
      />

      <div className="grid gap-12">
        <KpiRow count={4}>
          <Kpi label={t("albumPage.plays")} value={formatNumber(totalCount)} />
          <Kpi label={t("songsPlayed")} value={formatNumber(s.tracks.length)} />
          <Kpi
            label={t("albumPage.songsLength")}
            value={formatDuration(totalDuration)}
          />
          <Kpi
            label={t("rank.title")}
            value={rankLabel(rank.data, s.album.id)}
            loading={rank.isLoading}
            note={t("albumPage.rankDescription")}
          />
        </KpiRow>

        <Section title={t("mostPlayedSongs")}>
          {sorted.length === 0 ? (
            <p className="text-meta text-muted-foreground">
              {t("albumPage.noSongs")}
            </p>
          ) : (
            <ol>
              {sorted.map((row, i) => (
                <RankRow
                  key={row.track.id}
                  rank={i + 1}
                  share={max ? row.count / max : 0}
                  title={<TrackLink track={row.track} />}
                  value={formatNumber(row.count)}
                  actions={
                    <>
                      {!guest && (
                        <PlayButton
                          trackId={row.track.id}
                          name={row.track.name}
                        />
                      )}
                      <TrackOptions
                        track={row.track}
                        artistId={row.track.artists[0] ?? primaryArtist?.id}
                      />
                    </>
                  }
                />
              ))}
            </ol>
          )}
        </Section>

        <FirstLastCard
          first={{
            playedAt: s.firstLast.first.played_at,
            track: s.firstLast.first.track,
            images: s.album.images,
          }}
          last={{
            playedAt: s.firstLast.last.played_at,
            track: s.firstLast.last.track,
            images: s.album.images,
          }}
        />

        <div className="cols cols-2">
          <RankWidget
            description={t("albumPage.rankDescription")}
            currentId={s.album.id}
            rank={rank.data}
            loading={rank.isLoading}
            error={rank.error}
            retry={() => void rank.refetch()}
            resolve={(aid) => {
              const a =
                neighbours[aid] ?? (aid === s.album.id ? s.album : undefined);
              return a
                ? {
                    name: a.name,
                    href: `/album/${a.id}`,
                    cover: <Cover images={a.images} size={40} />,
                  }
                : undefined;
            }}
          />
          <Section title={t("context")}>
            <ul>
              {s.artists.map((a) => (
                <RankRow
                  key={a.id}
                  cover={
                    <SpotifyCover
                      item="artist"
                      id={a.id}
                      name={a.name}
                      images={a.images}
                      size={40}
                      kind="artist"
                    />
                  }
                  title={<ArtistLink artist={a} />}
                />
              ))}
            </ul>
          </Section>
        </div>
      </div>
    </>
  );
}
