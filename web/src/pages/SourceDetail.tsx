import type { ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { ArrowLeft, Waypoints } from "lucide-react";
import { api } from "@/api/endpoints";
import type {
  SourceDetailResponse,
  SourceSong,
  SourceSplit,
} from "@/api/types";
import {
  ChartCard,
  TooltipBox,
  axisProps,
  useChartColors,
} from "@/components/charts/chart-kit";
import { Cover, PlayButton, SpotifyCover } from "@/components/Cover";
import { Kpi, KpiRow } from "@/components/Kpi";
import { OpenSpotify } from "@/components/OpenSpotify";
import { RankRow } from "@/components/RankRow";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { Segmented } from "@/components/ui/segmented";
import { useApp } from "@/context/app-context";
import { dayToLocalDate } from "@/lib/calendar";
import { DateFormatter, relativeTime } from "@/lib/date";
import {
  formatCompact,
  formatDuration,
  formatNumber,
  formatRatio,
  imageFromUrl,
} from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import {
  defaultSplit,
  fillTimeline,
  skipRateText,
  sourceLink,
  sourceName,
  typeLabel,
} from "@/lib/sources";
import { formatBucketLong, formatBucketShort } from "@/lib/stats";
import { cn } from "@/lib/utils";

const NB = 100;

const SPLITS: SourceSplit[] = ["day", "week", "month", "year"];

function isSplit(v: string | null): v is SourceSplit {
  return v === "day" || v === "week" || v === "month" || v === "year";
}

/** Details of one listening source (/sources/detail?uri=…): plays, songs, skips. */
export default function SourceDetail() {
  const { t } = useTranslation("sources");
  const { interval } = useApp();
  const [params, setParams] = useSearchParams();
  const uri = params.get("uri") ?? "";
  const fromUrl = params.get("split");
  const split: SourceSplit = isSplit(fromUrl)
    ? fromUrl
    : defaultSplit(interval.start, interval.end);
  const setSplit = (v: SourceSplit) => {
    const next = new URLSearchParams(params);
    next.set("split", v);
    setParams(next, { replace: true });
  };

  const q = useQuery({
    queryKey: ["source-detail", uri, intervalKey(interval), split, NB],
    queryFn: () =>
      api.sourceDetail(uri, interval.start, interval.end, split, NB),
    placeholderData: keepPreviousData,
    enabled: uri !== "",
  });
  const data = q.data;
  const src = data?.source;
  const name = src ? sourceName(src) : t("detail.source");
  const link = src ? sourceLink(src) : null;
  const back = `/sources${fromUrl ? `?split=${fromUrl}` : ""}`;

  const splitControl = (
    <Segmented
      label={t("split.ariaLabel")}
      value={split}
      options={SPLITS.map((v) => ({ value: v, label: t(`split.${v}`) }))}
      onChange={setSplit}
    />
  );

  return (
    <>
      <Button
        asChild
        variant="ghost"
        className="text-muted-foreground -ml-3 mb-2"
      >
        <Link to={back}>
          <ArrowLeft className="size-4" aria-hidden />
          {t("detail.allSources")}
        </Link>
      </Button>
      <PageHeader
        title={name}
        leading={src && <SourceIcon src={src} />}
        subtitle={
          src &&
          (name === typeLabel(src.type)
            ? t("detail.source")
            : t("detail.typeSource", { type: typeLabel(src.type) }))
        }
        actions={
          link &&
          (link.external ? (
            <OpenSpotify kind="playlist" id={src!.id!} />
          ) : (
            <Button asChild variant="outline">
              <Link to={link.href}>
                {src?.type === "artist"
                  ? t("detail.artistStats")
                  : t("detail.albumStats")}
              </Link>
            </Button>
          ))
        }
      />

      {uri === "" && (
        <Section>
          <EmptyState title={t("detail.noneSelected.title")}>
            {t("detail.noneSelected.text")}
          </EmptyState>
        </Section>
      )}
      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}
      {q.isLoading && <LoadingRows rows={8} />}

      {data && (
        <div
          className={cn(
            "grid gap-12 transition-opacity",
            q.isPlaceholderData && "opacity-60",
          )}
        >
          <div>
            {data.contextSince && (
              <p className="text-meta text-muted-foreground mb-3">
                {t("detail.since", {
                  date: DateFormatter.longDate(new Date(data.contextSince)),
                })}
              </p>
            )}
            <Tiles data={data} />
          </div>
          {data.source.count === 0 && data.source.events === 0 ? (
            <Section>
              <EmptyState title={t("detail.emptyPeriod.title")}>
                {t("detail.emptyPeriod.text")}
              </EmptyState>
            </Section>
          ) : (
            <>
              <div className="cols cols-wide">
                <TimelineChart
                  data={data}
                  split={split}
                  actions={splitControl}
                />
                <HoursChart hours={data.hours} />
              </div>
              <div className="grid items-start gap-12 xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] xl:gap-12">
                <Section
                  title={t("detail.songs.title")}
                  description={
                    data.songs.length >= NB
                      ? t("detail.songs.descriptionLimited", { nb: NB })
                      : t("detail.songs.description")
                  }
                >
                  {data.songs.length === 0 ? (
                    <EmptyState title={t("detail.songs.empty")} />
                  ) : (
                    <SongList songs={data.songs} />
                  )}
                </Section>
                <div className="grid min-w-0 gap-12">
                  <Section
                    title={t("detail.mostSkipped.title")}
                    description={t("detail.mostSkipped.description")}
                  >
                    {data.mostSkipped.length === 0 ? (
                      <EmptyState title={t("detail.mostSkipped.empty.title")}>
                        {t("detail.mostSkipped.empty.text")}
                      </EmptyState>
                    ) : (
                      <SongList songs={data.mostSkipped} skipFirst />
                    )}
                  </Section>
                  {data.artists.length > 0 && <Artists data={data} />}
                </div>
              </div>
            </>
          )}
        </div>
      )}
    </>
  );
}

function SourceIcon({ src }: { src: SourceDetailResponse["source"] }) {
  const box = "size-20! md:size-40!";
  if (src.type === "none" || !src.image)
    return (
      <span
        className={cn(
          "bg-accent text-muted-foreground rounded-art flex shrink-0 items-center justify-center",
          box,
        )}
        aria-hidden
      >
        <Waypoints className="size-1/3" />
      </span>
    );
  return (
    <Cover
      images={imageFromUrl(src.image)}
      size={160}
      kind={src.type === "artist" ? "artist" : "album"}
      className={box}
    />
  );
}

function Tiles({ data }: { data: SourceDetailResponse }) {
  const { t } = useTranslation("sources");
  const s = data.source;
  return (
    <KpiRow count={4}>
      <Kpi
        label={t("detail.tiles.plays")}
        value={formatNumber(s.count)}
        note={t("detail.tiles.share", { share: formatRatio(s.share, 1) })}
      />
      <Kpi
        label={t("detail.tiles.listeningTime")}
        value={formatDuration(s.durationMs)}
      />
      <Kpi
        label={t("detail.tiles.songs")}
        value={formatNumber(data.tracks)}
        note={
          data.lastPlayedAt
            ? t("detail.lastPlayed", {
                time: relativeTime(new Date(data.lastPlayedAt)),
              })
            : undefined
        }
      />
      <Kpi
        label={t("detail.tiles.skipRate")}
        value={s.events > 0 ? formatRatio(s.skips / s.events, 0) : "–"}
        note={
          s.events > 0
            ? t("detail.skippedOf", {
                skips: formatNumber(s.skips),
                total: formatNumber(s.events),
              })
            : t("detail.tiles.notMeasured")
        }
      />
    </KpiRow>
  );
}

function TimelineChart({
  data,
  split,
  actions,
}: {
  data: SourceDetailResponse;
  split: SourceSplit;
  actions: ReactNode;
}) {
  const { t } = useTranslation("sources");
  const colors = useChartColors();
  const ax = axisProps(colors);
  const rows = fillTimeline(
    data.timeline.map((t) => ({ date: t.date, counts: { plays: t.count } })),
    split,
  ).map((t) => ({ date: t.date, plays: t.counts.plays ?? 0 }));
  const label = (date: string, long: boolean) => {
    const d = dayToLocalDate(date);
    return long ? formatBucketLong(d, split) : formatBucketShort(d, split);
  };
  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    return (
      <TooltipBox
        title={
          split === "week"
            ? t("chart.weekFrom", { date: label(p.date, true) })
            : label(p.date, true)
        }
        rows={[
          {
            color: colors.bar,
            value: formatNumber(p.plays),
            label: t("chart.plays"),
          },
        ]}
      />
    );
  };
  return (
    <ChartCard
      title={t("detail.timeline.title")}
      description={t("detail.timeline.description")}
      actions={actions}
      height={260}
      empty={
        rows.length === 0 ? <EmptyState title={t("chart.empty")} /> : undefined
      }
      table={{
        columns: [t("chart.period"), t("chart.plays")],
        rows: rows.map((r) => [label(r.date, true), formatNumber(r.plays)]),
      }}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={rows}
          margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          barCategoryGap="20%"
          accessibilityLayer
        >
          <CartesianGrid vertical={false} stroke={colors.grid} />
          <XAxis
            dataKey="date"
            {...ax}
            minTickGap={16}
            tickFormatter={(d: string) => label(d, false)}
          />
          <YAxis
            {...ax}
            axisLine={false}
            width={44}
            tickFormatter={formatCompact}
            allowDecimals={false}
          />
          <Tooltip
            content={renderTooltip}
            cursor={{ fill: colors.grid }}
            isAnimationActive={false}
          />
          <Bar
            dataKey="plays"
            name={t("chart.plays")}
            fill={colors.bar}
            maxBarSize={28}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}

function HoursChart({ hours }: { hours: number[] }) {
  const { t } = useTranslation("sources");
  const colors = useChartColors();
  const ax = axisProps(colors);
  const rows = hours.map((plays, hour) => ({ hour, plays }));
  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    return (
      <TooltipBox
        title={t("detail.hours.range", { hour: p.hour })}
        rows={[
          {
            color: colors.bar,
            value: formatNumber(p.plays),
            label: t("chart.plays"),
          },
        ]}
      />
    );
  };
  return (
    <ChartCard
      title={t("detail.hours.title")}
      description={t("detail.hours.description")}
      height={260}
      empty={
        hours.every((h) => h === 0) ? (
          <EmptyState title={t("detail.hours.empty")} />
        ) : undefined
      }
      table={{
        columns: [t("detail.hours.hour"), t("chart.plays")],
        rows: rows.map((r) => [`${r.hour}:00`, formatNumber(r.plays)]),
      }}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={rows}
          margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          barCategoryGap="15%"
          accessibilityLayer
        >
          <CartesianGrid vertical={false} stroke={colors.grid} />
          <XAxis
            dataKey="hour"
            {...ax}
            ticks={[0, 6, 12, 18]}
            interval={0}
            tickFormatter={(h: number) => String(h).padStart(2, "0")}
          />
          <YAxis
            {...ax}
            axisLine={false}
            width={36}
            tickFormatter={formatCompact}
            allowDecimals={false}
          />
          <Tooltip
            content={renderTooltip}
            cursor={{ fill: colors.grid }}
            isAnimationActive={false}
          />
          <Bar
            dataKey="plays"
            name={t("chart.plays")}
            fill={colors.bar}
            isAnimationActive={false}
          />
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}

/** Songs with plays and skips from the source; skipFirst = skip rate as main number. */
function SongList({
  songs,
  skipFirst = false,
}: {
  songs: SourceSong[];
  skipFirst?: boolean;
}) {
  const { t } = useTranslation("sources");
  return (
    <ol>
      {songs.map((s, i) => {
        const name = s.track?.name ?? s.trackId;
        const skips = skipRateText(s.skips, s.events);
        return (
          <RankRow
            key={s.trackId}
            rank={i + 1}
            cover={
              <SpotifyCover
                item="track"
                id={s.trackId}
                name={name}
                images={s.album?.images}
                size={40}
              />
            }
            title={
              <Link
                to={`/song/${encodeURIComponent(s.trackId)}`}
                className="hover:underline"
              >
                {name}
              </Link>
            }
            meta={s.artist?.name ?? ""}
            value={
              skipFirst
                ? formatRatio(s.skips / Math.max(1, s.events), 0)
                : formatNumber(s.plays)
            }
            valueNote={
              <span className="max-sm:hidden">
                {skipFirst
                  ? t("detail.skippedOf", { skips: s.skips, total: s.events })
                  : (skips ??
                    (s.lastPlayedAt
                      ? t("detail.lastPlayed", {
                          time: relativeTime(new Date(s.lastPlayedAt)),
                        })
                      : ""))}
              </span>
            }
            actions={<PlayButton trackId={s.trackId} name={name} />}
          />
        );
      })}
    </ol>
  );
}

function Artists({ data }: { data: SourceDetailResponse }) {
  const { t } = useTranslation("sources");
  return (
    <Section
      title={t("detail.artists.title")}
      description={t("detail.artists.description")}
    >
      <ol>
        {data.artists.map((a, i) => (
          <RankRow
            key={a.artist.id}
            rank={i + 1}
            cover={
              <SpotifyCover
                item="artist"
                id={a.artist.id}
                name={a.artist.name}
                images={a.artist.images}
                size={40}
                kind="artist"
              />
            }
            title={
              <Link
                to={`/artist/${encodeURIComponent(a.artist.id)}`}
                className="hover:underline"
              >
                {a.artist.name}
              </Link>
            }
            value={formatNumber(a.plays)}
            valueNote={t("chart.plays")}
            actions={
              <PlayButton
                trackId={a.artist.id}
                name={a.artist.name}
                kind="artist"
              />
            }
          />
        ))}
      </ol>
    </Section>
  );
}
