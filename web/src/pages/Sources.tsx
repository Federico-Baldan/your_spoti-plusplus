import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { CSSProperties, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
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
import { ChevronRight, Info, Waypoints } from "lucide-react";
import { Link } from "react-router";
import { api } from "@/api/endpoints";
import type { SourceSplit, SourcesResponse } from "@/api/types";
import {
  ChartCard,
  Legend,
  TooltipBox,
  axisProps,
  useChartColors,
} from "@/components/charts/chart-kit";
import { Column, type BarBox } from "@/components/charts/recharts-marks";
import { Cover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { Kpi, KpiRow } from "@/components/Kpi";
import { RankRow } from "@/components/RankRow";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Skeleton } from "@/components/ui/skeleton";
import { Segmented } from "@/components/ui/segmented";
import { useApp } from "@/context/app-context";
import { dayToLocalDate } from "@/lib/calendar";
import { DateFormatter } from "@/lib/date";
import {
  formatCompact,
  formatNumber,
  formatRatio,
  imageFromUrl,
} from "@/lib/format";
import { intervalKey } from "@/lib/intervals";
import {
  defaultSplit,
  fillTimeline,
  presentTypes,
  skipRateText,
  sourceDetailHref,
  sourceName,
  timelineRows,
  typeLabel,
  typeShare,
  typeSlot,
} from "@/lib/sources";
import { formatBucketLong, formatBucketShort } from "@/lib/stats";
import { cn } from "@/lib/utils";

const NB = 30;

const SPLITS: SourceSplit[] = ["day", "week", "month", "year"];

function isSplit(v: string | null): v is SourceSplit {
  return v === "day" || v === "week" || v === "month" || v === "year";
}

/** CSS colour of a type (fixed slot per type, unknown types get the "Andere" colour). */
function typeColor(type: string): string {
  const slot = typeSlot(type);
  return slot < 0 ? "var(--series-other)" : `var(--series-${slot + 1})`;
}

export default function Sources() {
  const { t } = useTranslation("sources");
  const { interval } = useApp();
  const [params, setParams] = useSearchParams();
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
    queryKey: ["sources", intervalKey(interval), split, NB],
    queryFn: () => api.sources(interval.start, interval.end, split, NB),
    placeholderData: keepPreviousData,
  });
  const data = q.data;
  const stale = q.isPlaceholderData;

  return (
    <>
      <PageHeader title={t("title")} subtitle={t("subtitle")} />

      {q.error && !data && (
        <ErrorState error={q.error} retry={() => void q.refetch()} />
      )}

      {q.isLoading && <LoadingState />}

      {data && data.contextSince === null && (
        <Section>
          <EmptyState
            icon={<Waypoints className="size-6" />}
            title={t("collecting.title")}
          >
            {t("collecting.text")}
          </EmptyState>
        </Section>
      )}

      {data && data.contextSince !== null && (
        <div
          className={cn(
            "grid gap-12 transition-opacity",
            stale && "opacity-60",
          )}
        >
          <div>
            <p className="text-meta text-muted-foreground mb-4 flex items-start gap-2">
              <Info className="mt-0.5 size-4 shrink-0" aria-hidden />
              <span>
                {t("since", {
                  date: DateFormatter.longDate(new Date(data.contextSince)),
                })}
              </span>
            </p>
            <KpiRow count={4}>
              <Kpi
                label={t("stats.known")}
                value={formatNumber(data.totals.known)}
                note={t("stats.ofPlays", {
                  n: formatNumber(data.totals.plays),
                })}
              />
              <Kpi
                label={t("stats.fromCollection")}
                value={formatRatio(typeShare(data, "collection"), 0)}
              />
              <Kpi
                label={t("stats.fromPlaylists")}
                value={formatRatio(typeShare(data, "playlist"), 0)}
              />
              <Kpi
                label={t("stats.unknown")}
                value={formatNumber(data.totals.unknown)}
                note={t("stats.unknownHint")}
              />
            </KpiRow>
          </div>

          {data.totals.known === 0 ? (
            <Section>
              <EmptyState title={t("noKnown.title")}>
                {t("noKnown.text")}
              </EmptyState>
            </Section>
          ) : (
            <>
              <div className="cols cols-wide">
                <TypeDistribution data={data} />
                <TimelineChart
                  data={data}
                  split={split}
                  footer={
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span
                        className="text-meta text-muted-foreground font-normal"
                        aria-hidden
                      >
                        {t("split.label")}
                      </span>
                      <Segmented
                        label={t("split.ariaLabel")}
                        value={split}
                        options={SPLITS.map((v) => ({
                          value: v,
                          label: t(`split.${v}`),
                        }))}
                        onChange={setSplit}
                      />
                    </div>
                  }
                />
              </div>
              <TopSources data={data} split={split} />
            </>
          )}
        </div>
      )}
    </>
  );
}

function LoadingState() {
  return (
    <div aria-hidden>
      <div className="kpis mb-12" style={{ "--k": 4 } as CSSProperties}>
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i}>
            <Skeleton className="mb-2 h-4 w-24" />
            <Skeleton className="h-10 w-20" />
          </div>
        ))}
      </div>
      <div className="border-rule border-t-2 pt-4">
        <LoadingRows rows={6} />
      </div>
    </div>
  );
}

/** Share per type as horizontal bars (sorted by count, as the server sends it). */
function TypeDistribution({ data }: { data: SourcesResponse }) {
  const { t } = useTranslation("sources");
  const rows = data.byType.filter((b) => b.count > 0);
  return (
    <Section
      title={t("distribution.title")}
      description={t("distribution.description")}
    >
      <ul aria-label={t("distribution.title")}>
        {rows.map((b) => {
          const share = data.totals.known > 0 ? b.count / data.totals.known : 0;
          return (
            <RankRow
              key={b.type}
              share={share}
              title={
                <span className="flex min-w-0 items-center gap-2">
                  <span
                    className="size-2.5 shrink-0 rounded-[2px]"
                    style={{ background: typeColor(b.type) }}
                    aria-hidden
                  />
                  <span className="truncate">{typeLabel(b.type)}</span>
                </span>
              }
              value={formatRatio(share, 0)}
              valueNote={formatNumber(b.count)}
            />
          );
        })}
      </ul>
    </Section>
  );
}

/** Stacked bars per period, one segment per type. */
function TimelineChart({
  data,
  split,
  footer,
}: {
  data: SourcesResponse;
  split: SourceSplit;
  footer: ReactNode;
}) {
  const { t } = useTranslation("sources");
  const colors = useChartColors();
  const ax = axisProps(colors);
  const types = presentTypes(data);
  const rows = timelineRows(fillTimeline(data.timeline, split), types);
  const label = (date: string, long: boolean) => {
    const d = dayToLocalDate(date);
    return long ? formatBucketLong(d, split) : formatBucketShort(d, split);
  };

  const renderTooltip = ({ active, payload }: TooltipContentProps) => {
    const p = payload?.[0]?.payload as (typeof rows)[number] | undefined;
    if (!active || !p) return null;
    const tipRows = [...types]
      .reverse()
      .filter((type) => Number(p[type] ?? 0) > 0)
      .map((type) => ({
        color: typeColor(type),
        value: formatNumber(Number(p[type] ?? 0)),
        label: typeLabel(type),
      }));
    return (
      <TooltipBox
        title={
          split === "week"
            ? t("chart.weekFrom", { date: label(p.date, true) })
            : label(p.date, true)
        }
        rows={
          tipRows.length > 0
            ? tipRows
            : [{ value: "–", label: t("chart.noPlays") }]
        }
      />
    );
  };

  return (
    <ChartCard
      title={t("chart.byTypeTitle")}
      description={t("chart.byTypeDescription")}
      height={280}
      empty={
        rows.length === 0 ? <EmptyState title={t("chart.empty")} /> : undefined
      }
      legend={
        types.length >= 2 ? (
          <Legend
            items={types.map((type) => ({
              color: typeColor(type),
              label: typeLabel(type),
            }))}
          />
        ) : undefined
      }
      table={{
        columns: [t("chart.period"), ...types.map(typeLabel)],
        rows: rows.map((r) => [
          label(r.date, true),
          ...types.map((type) => formatNumber(Number(r[type] ?? 0))),
        ]),
      }}
      className="min-w-0"
      footer={footer}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart
          data={rows}
          margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
          barCategoryGap="14%"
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
            cursor={false}
            isAnimationActive={false}
          />
          {types.map((type, i) => (
            <Bar
              key={type}
              dataKey={type}
              name={typeLabel(type)}
              stackId="types"
              maxBarSize={34}
              isAnimationActive={false}
              shape={(box: BarBox & { payload?: (typeof rows)[number] }) => (
                <Column
                  box={box}
                  label={box.payload?.date}
                  fill={typeColor(type)}
                  stroke={colors.surface}
                  // Only the segment on top has a rounded end.
                  radius={
                    types
                      .slice(i + 1)
                      .some((above) => Number(box.payload?.[above] ?? 0) > 0)
                      ? 0
                      : 6
                  }
                />
              )}
            />
          ))}
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  );
}

/** Top sources by plays, with the skip rate measured in that source. */
function TopSources({
  data,
  split,
}: {
  data: SourcesResponse;
  split: SourceSplit;
}) {
  const { t } = useTranslation("sources");
  return (
    <Section title={t("top.title")} description={t("top.description")}>
      {data.sources.length === 0 ? (
        <EmptyState title={t("top.empty")} />
      ) : (
        <ol>
          {data.sources.map((s, i) => {
            const name = sourceName(s);
            const skips = skipRateText(s.skips, s.events);
            const href = sourceDetailHref(s.uri, split);
            return (
              <li key={`${s.uri}-${i}`} className="border-t">
                <Link
                  to={href}
                  className="hover:bg-accent/50 flex min-h-14 items-center gap-3 py-2 -outline-offset-2"
                >
                  <span className="figure text-figure text-muted-foreground w-7 shrink-0">
                    {i + 1}
                  </span>
                  {s.type === "none" || !s.image ? (
                    <span
                      className="bg-accent rounded-art flex size-10 shrink-0 items-center justify-center"
                      style={{ color: typeColor(s.type) }}
                      aria-hidden
                    >
                      <Waypoints className="size-4" />
                    </span>
                  ) : (
                    <Cover
                      images={imageFromUrl(s.image)}
                      size={40}
                      kind={s.type === "artist" ? "artist" : "album"}
                    />
                  )}
                  <span className="min-w-0 flex-1">
                    <span className="text-ui block truncate font-semibold">
                      {name}
                    </span>
                    <span className="text-meta text-muted-foreground block truncate">
                      {[
                        name === typeLabel(s.type) ? null : typeLabel(s.type),
                        skips,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </span>
                  <span className="shrink-0 text-right">
                    <span className="figure text-figure block" aria-hidden>
                      {formatNumber(s.count)}
                    </span>
                    <span className="sr-only">
                      {t("plays", { count: s.count, n: formatNumber(s.count) })}
                    </span>
                    <span className="text-meta text-muted-foreground tabular block">
                      {formatRatio(s.share, 1)}
                    </span>
                  </span>
                  <ChevronRight
                    className="text-muted-foreground size-4 shrink-0"
                    aria-hidden
                  />
                </Link>
              </li>
            );
          })}
        </ol>
      )}
    </Section>
  );
}
