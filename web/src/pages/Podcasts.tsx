import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Mic } from "lucide-react";
import { api } from "@/api/endpoints";
import type { SpokenKind } from "@/api/types";
import { IntervalLineCard } from "@/components/charts/IntervalLineCard";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { Kpi, KpiRow } from "@/components/Kpi";
import { RankRow } from "@/components/RankRow";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { useApp } from "@/context/app-context";
import { useIntervalQuery } from "@/hooks/use-interval-query";
import { DateFormatter } from "@/lib/date";
import { formatDuration, formatNumber, formatRatio } from "@/lib/format";
import { cn } from "@/lib/utils";
import { intervalKey } from "@/lib/intervals";
import { msToMinutes } from "@/lib/stats";
import { Segmented } from "@/components/ui/segmented";

const PAGE = 20;

/** Podcast and audiobook statistics, apart from the music. */
export default function Podcasts() {
  const { t } = useTranslation("podcasts");
  const [kind, setKind] = useState<SpokenKind>("");
  /** Show whose episodes are listed (null = all, "" = without a name). */
  const [show, setShow] = useState<string | null>(null);
  const q = useIntervalQuery(["podcasts", "summary", kind], (i) =>
    api.podcastSummary(i.start, i.end, kind),
  );
  const s = q.data;
  const showName = (name: string) => name || t("unknownShow");

  return (
    <>
      <PageHeader title={t("title")} subtitle={t("subtitle")} />
      {q.error && !s && <ErrorState error={q.error} retry={q.refetch} />}
      {s && !s.ever && kind === "" ? (
        <EmptyState
          icon={<Mic className="size-6" aria-hidden />}
          title={t("empty.title")}
        >
          {t("empty.body")}
        </EmptyState>
      ) : (
        <div className="grid gap-12">
          <div className="grid gap-4">
            <Segmented<SpokenKind>
              label={t("kind.label")}
              value={kind}
              onChange={(k) => {
                setKind(k);
                setShow(null);
              }}
              options={[
                { value: "", label: t("kind.all") },
                { value: "episode", label: t("kind.episode") },
                { value: "audiobook", label: t("kind.audiobook") },
              ]}
            />
            {/* no tiles beside the error: they would load for ever */}
            {(s || q.isLoading) && (
              <KpiRow count={4}>
                <Kpi
                  label={t("tiles.time")}
                  loading={!s}
                  value={s && formatDuration(s.ms)}
                />
                <Kpi
                  label={t("tiles.episodes")}
                  loading={!s}
                  value={s && formatNumber(s.episodes)}
                />
                <Kpi
                  label={t("tiles.shows")}
                  loading={!s}
                  value={s && formatNumber(s.shows)}
                />
                <Kpi
                  label={t("tiles.share")}
                  loading={!s}
                  value={s && formatRatio(spokenShare(s), 0)}
                  note={
                    s &&
                    t("tiles.music", { duration: formatDuration(s.musicMs) })
                  }
                />
              </KpiRow>
            )}
          </div>
          {s && s.ms + s.musicMs > 0 && (
            <Balance ms={s.ms} musicMs={s.musicMs} />
          )}
          <IntervalLineCard
            title={t("timeline.title")}
            description={t("timeline.description")}
            queryKey={`podcasts-${kind || "all"}`}
            fetch={(i) => api.podcastTimePer(i.start, i.end, i.timesplit, kind)}
            value={(r) => msToMinutes(r.count)}
            valueFormat={formatNumber}
            valueLabel={t("timeline.valueLabel")}
          />
          <div className="cols cols-2 items-start">
            <Shows kind={kind} showName={showName} onPick={setShow} />
            <Episodes
              kind={kind}
              show={show}
              showName={showName}
              onAll={() => setShow(null)}
            />
          </div>
          <p className="text-meta text-muted-foreground">
            {s?.importedUntil
              ? t("importedUntil", {
                  date: DateFormatter.dayMonthYear(new Date(s.importedUntil)),
                })
              : t("noImport")}{" "}
            {t("attribution")}
          </p>
        </div>
      )}
    </>
  );
}

const spokenShare = (s: { ms: number; musicMs: number }) =>
  s.ms + s.musicMs > 0 ? s.ms / (s.ms + s.musicMs) : 0;

/** Rows of a ranked list, loaded page by page. */
function useRanked<T>(
  key: unknown[],
  fetch: (start: Date, end: Date, offset: number) => Promise<T[]>,
) {
  const { interval } = useApp();
  const q = useInfiniteQuery({
    queryKey: ["podcasts", ...key, intervalKey(interval)],
    queryFn: ({ pageParam }) => fetch(interval.start, interval.end, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.length >= PAGE ? pages.length * PAGE : undefined,
    placeholderData: keepPreviousData,
  });
  return { ...q, rows: q.data?.pages.flat() ?? [] };
}

function RankedList<T>({
  q,
  render,
}: {
  q: ReturnType<typeof useRanked<T>>;
  render: (row: T, index: number) => ReactNode;
}) {
  const { t } = useTranslation("podcasts");
  if (q.isLoading) return <LoadingRows rows={5} />;
  if (q.error && q.rows.length === 0)
    return <ErrorState error={q.error} retry={() => void q.refetch()} />;
  if (q.rows.length === 0) return <EmptyState title={t("nothingInPeriod")} />;
  return (
    <>
      <ol>{q.rows.map(render)}</ol>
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
    </>
  );
}

/** Music and spoken word as one bar in two parts. */
function Balance({ ms, musicMs }: { ms: number; musicMs: number }) {
  const { t } = useTranslation("podcasts");
  const spoken = ms / (ms + musicMs);
  const parts = [
    {
      key: "music",
      share: 1 - spoken,
      color: "bg-accent",
      text: t("balance.music", {
        duration: formatDuration(musicMs),
        percent: formatRatio(1 - spoken, 0),
      }),
    },
    {
      key: "spoken",
      share: spoken,
      color: "bg-bar",
      text: t("balance.spoken", {
        duration: formatDuration(ms),
        percent: formatRatio(spoken, 0),
      }),
    },
  ];
  return (
    <Section title={t("balance.title")}>
      <div className="flex h-7 gap-0.5" aria-hidden>
        {parts.map((p) => (
          <span
            key={p.key}
            className={cn("block h-full min-w-0 rounded-[4px]", p.color)}
            // Even a sliver stays visible.
            style={{ flex: `${p.share} 1 0`, minWidth: p.share > 0 ? 10 : 0 }}
          />
        ))}
      </div>
      <ul className="text-ui mt-2 flex flex-wrap gap-x-6 gap-y-1">
        {parts.map((p) => (
          <li key={p.key} className="flex items-center gap-2">
            <span
              className={cn("size-2.5 shrink-0 rounded-[2px]", p.color)}
              aria-hidden
            />
            {p.text}
          </li>
        ))}
      </ul>
    </Section>
  );
}

function Shows({
  kind,
  showName,
  onPick,
}: {
  kind: SpokenKind;
  showName: (name: string) => string;
  onPick: (name: string) => void;
}) {
  const { t } = useTranslation("podcasts");
  const q = useRanked(["shows", kind], (start, end, offset) =>
    api.podcastShows(start, end, kind, PAGE, offset),
  );
  return (
    <Section title={t("shows.title")} description={t("shows.description")}>
      <RankedList
        q={q}
        render={(x, i) => (
          <RankRow
            key={`${x.kind}:${x.name}`}
            rank={i + 1}
            share={x.ms / Math.max(1, q.rows[0]?.ms ?? 1)}
            title={
              <button
                type="button"
                onClick={() => onPick(x.name)}
                className="hit-44 cursor-pointer text-left underline-offset-4 hover:underline"
              >
                {showName(x.name)}
              </button>
            }
            meta={t("episodeCount", { count: x.episodes })}
            // "18 Std. 27 Min." has to fit on a phone.
            value={
              <span className="max-sm:text-ui">{formatDuration(x.ms)}</span>
            }
            valueClassName="w-32 sm:w-40"
          />
        )}
      />
    </Section>
  );
}

function Episodes({
  kind,
  show,
  showName,
  onAll,
}: {
  kind: SpokenKind;
  show: string | null;
  showName: (name: string) => string;
  onAll: () => void;
}) {
  const { t } = useTranslation("podcasts");
  const q = useRanked(["episodes", kind, show], (start, end, offset) =>
    show === null
      ? api.podcastEpisodes(start, end, kind, PAGE, offset)
      : api.podcastEpisodes(start, end, kind, PAGE, offset, show),
  );
  return (
    <Section
      title={
        show === null
          ? t("episodes.title")
          : t("episodes.ofShow", { name: showName(show) })
      }
      actions={
        show !== null && (
          <Button variant="ghost" size="sm" onClick={onAll}>
            {t("episodes.showAll")}
          </Button>
        )
      }
    >
      <RankedList
        q={q}
        render={(x, i) => {
          const name = x.name || t("unknownEpisode");
          return (
            <RankRow
              key={`${x.url}:${x.name}:${i}`}
              title={
                x.url ? (
                  <a
                    href={x.url}
                    rel="noreferrer"
                    className="underline-offset-4 hover:underline"
                  >
                    {name}
                  </a>
                ) : (
                  name
                )
              }
              meta={`${showName(x.show)} · ${DateFormatter.dayMonthYear(new Date(x.lastPlayedAt))}`}
              value={formatDuration(x.ms)}
            />
          );
        }}
      />
    </Section>
  );
}
