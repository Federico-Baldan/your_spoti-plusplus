import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Fragment, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { ChevronLeft, ChevronRight, History, ListPlus } from "lucide-react";
import { api } from "@/api/endpoints";
import type { OnThisDayYear } from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { RankRow } from "@/components/RankRow";
import { ArtistLink, ArtistLinks, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useApp } from "@/context/app-context";
import { usePlaylist } from "@/context/playlist-context";
import { DateFormatter, localDate } from "@/lib/date";
import { formatDuration, formatNumber } from "@/lib/format";
import { isDay, shiftDay } from "@/lib/on-this-day";

export default function OnThisDay() {
  const { t } = useTranslation("onThisDay");
  const [params, setParams] = useSearchParams();
  const asked = params.get("date");
  const date = isDay(asked) ? asked : "";
  const q = useQuery({
    queryKey: ["on-this-day", date],
    queryFn: () => (date ? api.onThisDay(date) : api.onThisDay()),
    placeholderData: keepPreviousData,
  });
  const data = q.data;
  const shown = date || data?.date;
  const id = useId();
  const go = (day: string) => setParams({ date: day }, { replace: true });
  const [year] = useState(() => new Date().getFullYear());

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
      />
      {shown && (
        <div className="mb-10 flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="icon"
            onClick={() => go(shiftDay(shown, -1))}
            aria-label={t("previousDay")}
          >
            <ChevronLeft className="size-4" aria-hidden />
          </Button>
          <label htmlFor={id} className="sr-only">
            {t("day")}
          </label>
          {/* <Input> wraps itself in a full-width div: size it from outside. */}
          <div className="w-44">
            <Input
              id={id}
              type="date"
              // Only month and day count; 29 February has no date every year.
              value={shown === "02-29" ? "" : `${year}-${shown}`}
              onChange={(e) => {
                const day = e.target.value.slice(5);
                if (isDay(day)) go(day);
              }}
            />
          </div>
          <Button
            variant="outline"
            size="icon"
            onClick={() => go(shiftDay(shown, 1))}
            aria-label={t("nextDay")}
          >
            <ChevronRight className="size-4" aria-hidden />
          </Button>
          <span className="figure text-figure ml-2">
            {DateFormatter.dayMonth(localDate(`2024-${shown}`))}
          </span>
        </div>
      )}
      {q.isLoading && <LoadingRows rows={6} />}
      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {data && data.years.length === 0 && (
        <EmptyState
          icon={<History className="size-6" aria-hidden />}
          title={t("empty.title")}
        >
          {data.since === null
            ? t("empty.noHistory")
            : data.hasFullYear
              ? t("empty.nothing", { date: day(data.since) })
              : t("empty.young", { date: day(data.since) })}
        </EmptyState>
      )}
      {data && data.years.length > 0 && (
        <div className="grid gap-12">
          {data.years.map((y) => (
            <Year key={y.year} year={y} />
          ))}
          <p className="text-meta text-muted-foreground">
            {t("since", { date: day(data.since ?? "") })}
          </p>
        </div>
      )}
    </>
  );
}

const day = (v: string) => DateFormatter.dayMonthYear(localDate(v));

// Date in a gutter on the left, what was heard that day beside it.
function Year({ year }: { year: OnThisDayYear }) {
  const { t } = useTranslation("onThisDay");
  const { guest } = useApp();
  const { openPlaylist } = usePlaylist();
  const id = useId();
  const h3 = "text-ui mb-2 font-semibold";
  return (
    <section
      aria-labelledby={id}
      className="border-rule grid gap-x-8 gap-y-4 border-t-2 pt-4 lg:grid-cols-[14rem_minmax(0,1fr)]"
    >
      <header className="flex flex-wrap items-end justify-between gap-x-4 gap-y-2 lg:flex-col lg:items-start lg:justify-start">
        <div>
          <h2 id={id} className="headline text-title">
            {localDate(year.date).getFullYear()}
          </h2>
          <p className="text-meta text-muted-foreground">
            {t("yearsAgo", { count: year.yearsAgo })} · {day(year.date)}
          </p>
          <p className="text-meta text-muted-foreground tabular">
            {t("plays", {
              count: year.plays,
              formatted: formatNumber(year.plays),
            })}{" "}
            · {formatDuration(year.durationMs)}
          </p>
        </div>
        {!guest && year.trackIds.length > 0 && (
          <Button
            variant="outline"
            size="sm"
            onClick={() =>
              openPlaylist(
                { type: "specific", songIds: year.trackIds },
                { suggestedName: t("playlistName", { date: day(year.date) }) },
              )
            }
          >
            <ListPlus className="size-4" aria-hidden />
            {t("saveDay")}
          </Button>
        )}
      </header>
      <div className="grid gap-x-8 gap-y-6 md:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <section className="min-w-0">
          <h3 className={h3}>{t("topTracks")}</h3>
          <ol>
            {year.tracks.map((track) => (
              <RankRow
                key={track.id}
                cover={
                  <SpotifyCover
                    item="track"
                    id={track.id}
                    name={track.name}
                    images={track.album.images}
                    size={40}
                  />
                }
                title={<TrackLink track={track} />}
                meta={<ArtistLinks artists={track.artists} />}
                value={`${formatNumber(track.count)}×`}
                actions={<PlayButton trackId={track.id} name={track.name} />}
              />
            ))}
          </ol>
        </section>
        <div className="grid min-w-0 content-start gap-6">
          <section>
            <h3 className={h3}>{t("topArtists")}</h3>
            <ol>
              {year.artists.map((a) => (
                <RankRow
                  key={a.id}
                  title={<ArtistLink artist={a} />}
                  value={`${formatNumber(a.count)}×`}
                />
              ))}
            </ol>
          </section>
          {year.newArtists.length > 0 && (
            <section>
              <h3 className={h3}>{t("firstHeard")}</h3>
              <p className="text-ui border-t pt-3 leading-relaxed">
                {year.newArtists.map((a, i) => (
                  <Fragment key={a.id}>
                    {i > 0 && ", "}
                    <ArtistLink artist={a} />
                  </Fragment>
                ))}
              </p>
            </section>
          )}
        </div>
      </div>
    </section>
  );
}
