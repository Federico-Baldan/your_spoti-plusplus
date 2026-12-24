import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import { SpotifyCover } from "@/components/Cover";
import { ArtistLink, TrackLink } from "@/components/Links";
import { RankRow } from "@/components/RankRow";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { formatDuration, formatNumber } from "@/lib/format";

const NB = 5;

function More({ to, label }: { to: string; label: string }) {
  return (
    <p className="text-ui mt-3 font-semibold">
      <Link to={to} className="underline underline-offset-4">
        {label}
      </Link>
    </p>
  );
}

export function TopArtistsColumn() {
  const { t } = useTranslation("home");
  const { user } = useApp();
  const byTime = user?.settings.metricUsed === "duration";
  const q = useIntervalQuery(["top-artists", "home"], (i) =>
    api.topArtists(i.start, i.end, NB, 0),
  );
  return (
    <Section title={t("top.artists")}>
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : q.isLoading ? (
        <LoadingRows rows={NB} />
      ) : !q.data?.length ? (
        <EmptyState title={t("timeline.none")} />
      ) : (
        <>
          <ol className={q.stale ? "opacity-50" : undefined}>
            {q.data.map((r, i) => (
              <RankRow
                key={r.artist.id}
                rank={i + 1}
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
                meta={r.artist.genres?.slice(0, 2).join(", ") || undefined}
                value={
                  byTime ? formatDuration(r.duration_ms) : formatNumber(r.count)
                }
              />
            ))}
          </ol>
          <More to="/top/artists" label={t("top.allArtists")} />
        </>
      )}
    </Section>
  );
}

export function TopSongsColumn() {
  const { t } = useTranslation("home");
  const { user } = useApp();
  const byTime = user?.settings.metricUsed === "duration";
  const q = useIntervalQuery(["top-songs", "home"], (i) =>
    api.topSongs(i.start, i.end, NB, 0),
  );
  return (
    <Section title={t("top.songs")}>
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : q.isLoading ? (
        <LoadingRows rows={NB} />
      ) : !q.data?.length ? (
        <EmptyState title={t("timeline.none")} />
      ) : (
        <>
          <ol className={q.stale ? "opacity-50" : undefined}>
            {q.data.map((r, i) => (
              <RankRow
                key={r.track.id}
                rank={i + 1}
                cover={
                  <SpotifyCover
                    item="track"
                    id={r.track.id}
                    name={r.track.name}
                    images={r.album?.images}
                    size={40}
                  />
                }
                title={<TrackLink track={r.track} />}
                meta={r.artist && <ArtistLink artist={r.artist} />}
                value={
                  byTime ? formatDuration(r.duration_ms) : formatNumber(r.count)
                }
              />
            ))}
          </ol>
          <More to="/top/songs" label={t("top.allSongs")} />
        </>
      )}
    </Section>
  );
}
