import {
  keepPreviousData,
  useInfiniteQuery,
  useQuery,
} from "@tanstack/react-query";
import { useId, useState } from "react";
import { Tags } from "lucide-react";
import { Trans, useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { TopGenre } from "@/api/types";
import { GenreTimelineChart } from "@/components/charts/GenreTimelineChart";
import { ArtistLink, ArtistLinks } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { RankRow } from "@/components/RankRow";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { formatDuration, formatNumber, formatRatio } from "@/lib/format";
import { intervalKey } from "@/lib/intervals";

const PAGE = 20;

/** Genres of the listened artists, ranked and over time. */
export default function TopGenres() {
  const { t } = useTranslation("genres");
  const { interval, user } = useApp();
  const byDuration = user?.settings.metricUsed === "duration";
  const q = useInfiniteQuery({
    queryKey: [
      "genres",
      "top",
      intervalKey(interval),
      user?.settings.metricUsed,
    ],
    queryFn: ({ pageParam }) =>
      api.topGenres(interval.start, interval.end, PAGE, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      pages.length * PAGE < last.genreCount ? pages.length * PAGE : undefined,
    placeholderData: keepPreviousData,
  });
  const head = q.data?.pages[0];
  const genres = q.data?.pages.flatMap((p) => p.genres) ?? [];
  const share = (g: { count: number; duration_ms: number }) => {
    const total = byDuration ? head!.total.duration_ms : head!.total.count;
    return total > 0 ? (byDuration ? g.duration_ms : g.count) / total : 0;
  };

  return (
    <>
      <PageHeader title={t("title")} subtitle={t("subtitle")} />
      {q.isLoading && <LoadingRows rows={8} />}
      {q.error && !head && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {head && head.genreCount === 0 && (
        <Section>
          <EmptyState
            icon={<Tags className="size-6" aria-hidden />}
            title={
              head.total.count === 0 ? t("nothingInPeriod") : t("empty.title")
            }
          >
            {head.total.count === 0
              ? null
              : head.musicbrainz
                ? t("empty.waiting")
                : t("empty.off")}
          </EmptyState>
        </Section>
      )}
      {head && head.genreCount > 0 && (
        <div className="grid gap-12">
          <Section
            title={t("ranking")}
            description={t("coverage", {
              percent: formatRatio(share(head.covered), 0),
            })}
          >
            <ol>
              {genres.map((g, i) => (
                <Row
                  key={g.genre}
                  rank={i + 1}
                  genre={g}
                  share={share(g)}
                  // like the other rankings, the strip is relative to the top
                  bar={share(g) / share(genres[0]!) || 0}
                />
              ))}
            </ol>
            {q.isFetchNextPageError && <ErrorState error={q.error} />}
            {q.hasNextPage && (
              <div className="mt-3">
                <Button
                  variant="outline"
                  onClick={() => void q.fetchNextPage()}
                  disabled={q.isFetchingNextPage}
                >
                  {t("loadMore")}
                </Button>
              </div>
            )}
            {head.musicbrainz && (
              <p className="text-meta text-muted-foreground mt-3">
                {head.pending > 0 && (
                  <>{t("pending", { count: head.pending })} </>
                )}
                <Trans
                  t={t}
                  i18nKey="credit"
                  components={{
                    mb: (
                      <a
                        href="https://musicbrainz.org/"
                        rel="noreferrer"
                        className="underline underline-offset-4"
                      />
                    ),
                  }}
                />
              </p>
            )}
          </Section>
          <GenreTimelineChart />
        </div>
      )}
    </>
  );
}

/** One genre; its name opens the list of its artists. */
function Row({
  rank,
  genre,
  share,
  bar,
}: {
  rank: number;
  genre: TopGenre;
  share: number;
  bar: number;
}) {
  const { t } = useTranslation("genres");
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <RankRow
      rank={rank}
      share={bar}
      // "1.621 Wiedergaben" has to fit on a phone.
      valueClassName="w-32 sm:w-52"
      title={
        <button
          type="button"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => setOpen(!open)}
          className="hit-44 cursor-pointer text-left underline-offset-4 hover:underline"
        >
          {genre.genre}
        </button>
      }
      meta={
        <>
          {t("topArtists")} <ArtistLinks artists={genre.artists} />
        </>
      }
      value={formatRatio(share, 0)}
      valueNote={
        <>
          {t("plays", {
            count: genre.count,
            value: formatNumber(genre.count),
          })}
          <span className="max-sm:hidden">
            {" "}
            · {formatDuration(genre.duration_ms)}
          </span>
        </>
      }
    >
      <div id={id}>{open && <Artists genre={genre.genre} />}</div>
    </RankRow>
  );
}

function Artists({ genre }: { genre: string }) {
  const { t } = useTranslation("genres");
  const { interval, user } = useApp();
  const q = useQuery({
    queryKey: [
      "genres",
      "artists",
      genre,
      intervalKey(interval),
      user?.settings.metricUsed,
    ],
    queryFn: () => api.genreArtists(genre, interval.start, interval.end),
  });
  if (q.isLoading) return <LoadingRows rows={2} />;
  if (q.error)
    return <ErrorState error={q.error} retry={() => void q.refetch()} />;
  return (
    <ul
      aria-label={t("artists", { genre })}
      className="text-ui my-2 grid gap-1 pl-10 sm:grid-cols-2 sm:gap-x-6"
    >
      {q.data?.map((a) => (
        <li key={a.id} className="flex items-baseline justify-between gap-3">
          <span className="truncate">
            <ArtistLink artist={a} />
          </span>
          <span className="tabular text-muted-foreground text-meta shrink-0">
            {t("plays", { count: a.count })}
          </span>
        </li>
      ))}
    </ul>
  );
}
