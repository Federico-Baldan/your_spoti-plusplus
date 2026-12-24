import { useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, HeartHandshake, ListPlus } from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { Album, Artist, CollaborativeMode, Track } from "@/api/types";
import { SpotifyCover } from "@/components/Cover";
import { RankRow } from "@/components/RankRow";
import { AlbumLink, ArtistLink, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { TrackOptions } from "@/components/TrackSelection";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { intervalToDisplay } from "@/lib/date";
import {
  intervalKey,
  queryToDetail,
  resolveInterval,
  type IntervalDetail,
} from "@/lib/intervals";
import { formatNumber } from "@/lib/format";

type AffinityType = "songs" | "albums" | "artists";

interface Row {
  key: string;
  track?: Track;
  album?: Album;
  artist?: Artist;
  scores: Record<string, unknown>;
}

const WEEK: IntervalDetail = { type: "preset", name: "week" };

function isType(v: string | undefined): v is AffinityType {
  return v === "songs" || v === "albums" || v === "artists";
}

function isMode(v: string | undefined): v is CollaborativeMode {
  return v === "minima" || v === "average";
}

export default function AffinityResult() {
  const { t } = useTranslation("affinity");
  const params = useParams();
  const [search] = useSearchParams();
  const { user, accounts, guest } = useApp();
  const { openPlaylist } = usePlaylist();
  // "now" is fixed once, so the query key stays stable.
  const [now] = useState(() => new Date());

  const type = params.type;
  const mode = params.mode;
  const ids = (search.get("ids") ?? "").split(",").filter(Boolean);
  const detail = queryToDetail(search, "c") ?? WEEK;
  const me = user?._id ?? "";
  const realIds = [me, ...ids.filter((id) => id !== me)];

  // "Gesamt": from the oldest first listen of all compared people.
  const firstListens = accounts
    .filter((a) => realIds.includes(a.id))
    .map((a) => a.firstListenedAt)
    .filter((d): d is string => Boolean(d))
    .sort();
  const oldest = firstListens[0] ?? user?.firstListenedAt ?? null;
  const interval = resolveInterval(detail, oldest, now);
  const waitForAccounts = detail.type === "userbased" && accounts.length === 0;

  const valid = isType(type) && isMode(mode) && ids.length > 0;
  const q = useQuery({
    queryKey: [
      "collaborative",
      type,
      mode,
      [...ids].sort(),
      intervalKey(interval),
    ],
    enabled: valid && !waitForAccounts,
    queryFn: async (): Promise<Row[]> => {
      if (!isType(type) || !isMode(mode)) return [];
      if (type === "songs") {
        const res = await api.collaborativeSongs(
          ids,
          interval.start,
          interval.end,
          mode,
        );
        return res.map((r) => ({
          key: r.track.id,
          track: r.track,
          album: r.album,
          artist: r.artist,
          scores: r,
        }));
      }
      if (type === "albums") {
        const res = await api.collaborativeAlbums(
          ids,
          interval.start,
          interval.end,
          mode,
        );
        return res.map((r) => ({
          key: r.album.id,
          album: r.album,
          artist: r.artist,
          scores: r,
        }));
      }
      const res = await api.collaborativeArtists(
        ids,
        interval.start,
        interval.end,
        mode,
      );
      return res.map((r) => ({
        key: r.artist.id,
        artist: r.artist,
        scores: r,
      }));
    },
  });

  const usernameOf = (id: string) =>
    id === me
      ? (user?.username ?? t("result.you"))
      : (accounts.find((a) => a.id === id)?.username ??
        t("result.unknownUser"));

  const favouriteOf = (scores: Record<string, unknown>) => {
    let best: string | null = null;
    let bestValue = -Infinity;
    for (const id of realIds) {
      const v = scores[id];
      if (typeof v === "number" && v > bestValue) {
        bestValue = v;
        best = id;
      }
    }
    return best;
  };

  const back = (
    <Button
      asChild
      variant="ghost"
      className="text-muted-foreground -ml-3 mb-2"
    >
      <Link to="/collaborative/affinity">
        <ArrowLeft className="size-4" aria-hidden />
        {t("back")}
      </Link>
    </Button>
  );

  if (!valid) {
    return (
      <>
        {back}
        <PageHeader title={t("title")} showInterval={false} />
        <Section>
          <EmptyState
            icon={<HeartHandshake className="size-6" />}
            title={t("invalid.title")}
          >
            {t("invalid.text")}
          </EmptyState>
        </Section>
      </>
    );
  }

  const createPlaylist = () =>
    openPlaylist(
      {
        type: "affinity",
        userIds: realIds,
        mode,
        interval: {
          start: interval.start.getTime(),
          end: interval.end.getTime(),
        },
        nb: 50,
      },
      {
        suggestedName: t("result.playlistName", {
          names: realIds.map(usernameOf).join(", "),
        }),
      },
    );

  const rows = q.data ?? [];
  const numberOf = (v: unknown) =>
    typeof v === "number" ? formatNumber(Math.round(v)) : "–";

  return (
    <>
      {back}
      <PageHeader
        title={t(`result.title.${type}`)}
        showInterval={false}
        subtitle={
          <Trans
            t={t}
            i18nKey="result.subtitle"
            values={{
              names: realIds.map(usernameOf).join(", "),
              mode: t(`modes.${mode}.label`),
              interval: intervalToDisplay(interval.start, interval.end),
            }}
            components={{ period: <span className="tabular" /> }}
          />
        }
      />
      <Section
        title={t("result.ranking")}
        description={t("result.valueHint")}
        actions={
          type === "songs" && !guest && rows.length > 0 ? (
            <Button variant="outline" onClick={createPlaylist}>
              <ListPlus className="size-4" aria-hidden />
              {t("createPlaylist")}
            </Button>
          ) : undefined
        }
      >
        {q.isLoading || waitForAccounts ? (
          <LoadingRows rows={8} label={t("calculating")} />
        ) : q.error ? (
          <ErrorState error={q.error} retry={() => void q.refetch()} />
        ) : rows.length === 0 ? (
          <EmptyState
            icon={<HeartHandshake className="size-6" />}
            title={t("result.emptyTitle")}
          >
            {t("result.empty")}
          </EmptyState>
        ) : (
          <ol aria-label={t(`result.title.${type}`)}>
            {rows.map((r, index) => {
              const fav = favouriteOf(r.scores);
              return (
                <RankRow
                  key={r.key}
                  rank={index + 1}
                  cover={
                    r.track ? (
                      <SpotifyCover
                        item="track"
                        id={r.track.id}
                        name={r.track.name}
                        images={r.album?.images}
                        size={40}
                      />
                    ) : r.album ? (
                      <SpotifyCover
                        item="album"
                        id={r.album.id}
                        name={r.album.name}
                        images={r.album.images}
                        size={40}
                      />
                    ) : (
                      r.artist && (
                        <SpotifyCover
                          item="artist"
                          id={r.artist.id}
                          name={r.artist.name}
                          images={r.artist.images}
                          size={40}
                          kind="artist"
                        />
                      )
                    )
                  }
                  title={
                    r.track ? (
                      <TrackLink track={r.track} />
                    ) : r.album ? (
                      <AlbumLink album={r.album} />
                    ) : (
                      r.artist && <ArtistLink artist={r.artist} />
                    )
                  }
                  meta={
                    <>
                      {type !== "artists" && r.artist && (
                        <ArtistLink artist={r.artist} />
                      )}
                      {fav && (
                        <span className="block truncate">
                          {t("result.likedMostByName", {
                            name: usernameOf(fav),
                          })}
                        </span>
                      )}
                    </>
                  }
                  actions={
                    <>
                      {/* one column per person; on phones under the song */}
                      {realIds.map((id) => (
                        <span
                          key={id}
                          className="w-24 min-w-0 text-right max-md:hidden"
                        >
                          <span className="figure text-figure block">
                            {numberOf(r.scores[id])}
                          </span>
                          <span className="text-meta text-muted-foreground block truncate">
                            {usernameOf(id)}
                          </span>
                        </span>
                      ))}
                      {type === "songs" && r.track && (
                        <TrackOptions track={r.track} artistId={r.artist?.id} />
                      )}
                    </>
                  }
                >
                  <p className="text-meta text-muted-foreground tabular pl-10 md:hidden">
                    {realIds
                      .map(
                        (id) => `${usernameOf(id)} ${numberOf(r.scores[id])}`,
                      )
                      .join(" · ")}
                  </p>
                </RankRow>
              );
            })}
          </ol>
        )}
      </Section>
    </>
  );
}
