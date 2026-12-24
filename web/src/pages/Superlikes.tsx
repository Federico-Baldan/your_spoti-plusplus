import { useState } from "react";
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Heart, Undo2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/endpoints";
import type { SuperlikeItem } from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { RankRow } from "@/components/RankRow";
import { ArtistLinks, TrackLink } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import { toggleClass } from "@/components/ui/toggle-class";
import i18n from "@/i18n";
import { toastActionError } from "@/lib/action-errors";
import { DateFormatter } from "@/lib/date";
import { formatNumber } from "@/lib/format";

const PERIODS = [
  { key: "last30", days: 30 },
  { key: "last365", days: 365 },
  { key: "all", days: 0 },
] as const;
type PeriodKey = (typeof PERIODS)[number]["key"];

/** Ranking of the local superlikes, or the songs of one context. */
export default function Superlikes() {
  const { t } = useTranslation("superlikes");
  const [period, setPeriod] = useState<PeriodKey>("all");
  const [context, setContext] = useState<string | null>(null);

  const contexts = useQuery({
    queryKey: ["contexts"],
    queryFn: () => api.contexts(),
  });
  const ranking = useQuery({
    queryKey: ["superlikes", period],
    queryFn: () => {
      const days = PERIODS.find((p) => p.key === period)?.days ?? 0;
      const end = new Date();
      const start = days
        ? new Date(end.getTime() - days * 86_400_000)
        : new Date(0);
      return api.superlikes(start, end, 100);
    },
    enabled: context === null,
    placeholderData: keepPreviousData,
  });
  const byContext = useQuery({
    queryKey: ["context-tracks", context],
    queryFn: () => api.contextTracks(context!),
    enabled: context !== null,
  });

  const active = context === null ? ranking : byContext;
  const items = active.data ?? [];

  return (
    <>
      <PageHeader title={t("title")} subtitle={t("subtitle")} />

      <div className="mb-8 flex flex-wrap items-center gap-1">
        <span className="text-meta text-muted-foreground mr-2">
          {t("context")}
        </span>
        <button
          type="button"
          aria-pressed={context === null}
          className={toggleClass(context === null)}
          onClick={() => setContext(null)}
        >
          {t("all")}
        </button>
        {(contexts.data ?? []).map((c) => (
          <button
            key={c.id}
            type="button"
            aria-pressed={context === c.name}
            className={toggleClass(context === c.name)}
            onClick={() => setContext(c.name)}
          >
            {c.name}{" "}
            <span className="tabular text-muted-foreground ml-1">
              {c.count}
            </span>
          </button>
        ))}
      </div>

      <Section
        title={context ?? t("ranking")}
        actions={
          context === null && (
            <div className="flex flex-wrap gap-1">
              {PERIODS.map((p) => (
                <button
                  key={p.key}
                  type="button"
                  aria-pressed={period === p.key}
                  className={toggleClass(period === p.key)}
                  onClick={() => setPeriod(p.key)}
                >
                  {t(`periods.${p.key}`)}
                </button>
              ))}
            </div>
          )
        }
      >
        {active.isLoading ? (
          <LoadingRows rows={6} />
        ) : active.error ? (
          <ErrorState
            error={active.error}
            retry={() => void active.refetch()}
          />
        ) : items.length === 0 ? (
          <EmptyState
            icon={<Heart className="size-6" />}
            title={t("empty.title")}
          >
            {context === null ? t("empty.ranking") : t("empty.context")}
          </EmptyState>
        ) : (
          <SongList items={items} showCount={context === null} />
        )}
      </Section>
    </>
  );
}

/** Readable name of a superlike source ("" = saved before sources existed). */
function sourceLabel(source: string): string {
  return source || i18n.t("superlikes:unknownSource");
}

function SongList({
  items,
  showCount,
}: {
  items: SuperlikeItem[];
  showCount: boolean;
}) {
  const { t: tr } = useTranslation("superlikes");
  const qc = useQueryClient();
  const ids = items.map((i) => i.track_id);
  const tracks = useQuery({
    queryKey: ["tracks", ids],
    queryFn: () => api.tracks(ids),
    staleTime: 10 * 60_000,
  });
  const albumIds = [
    ...new Set(tracks.data?.map((t) => t.album).filter(Boolean) ?? []),
  ].sort();
  const albums = useQuery({
    queryKey: ["albums", albumIds],
    queryFn: () => api.albums(albumIds),
    enabled: albumIds.length > 0,
    staleTime: 10 * 60_000,
  });
  const artistIds = [
    ...new Set(tracks.data?.flatMap((t) => t.artists) ?? []),
  ].sort();
  const artists = useQuery({
    queryKey: ["artists", artistIds],
    queryFn: () => api.artists(artistIds),
    enabled: artistIds.length > 0,
    staleTime: 10 * 60_000,
  });
  const undo = useMutation({
    mutationFn: (id: string) => api.removeSuperlike(id),
    onSuccess: (_, id) => {
      void qc.invalidateQueries({ queryKey: ["superlikes"] });
      void qc.invalidateQueries({ queryKey: ["track-local", id] });
    },
    onError: (e) => toastActionError(e, tr("undoFailed")),
  });

  return (
    <ol>
      {items.map((it, i) => {
        const t = tracks.data?.find((x) => x.id === it.track_id);
        const al = albums.data?.find((x) => x.id === t?.album);
        const as = (t?.artists ?? [])
          .map((a) => artists.data?.find((x) => x.id === a))
          .filter((a) => a !== undefined);
        const name = it.name || t?.name || it.track_id;
        const date = new Date(it.last_liked_at);
        const sources = it.sources ?? [];
        const liked = (
          <time
            dateTime={date.toISOString()}
            title={showCount ? tr("lastSuperlike") : tr("assignedAt")}
          >
            {DateFormatter.dateTime(date)}
          </time>
        );
        return (
          <RankRow
            key={it.track_id}
            rank={i + 1}
            cover={
              <SpotifyCover
                item="track"
                id={it.track_id}
                name={name}
                images={al?.images}
                size={40}
              />
            }
            title={<TrackLink track={{ id: it.track_id, name }} />}
            meta={
              <>
                {as.length > 0 && <ArtistLinks artists={as} />}
                <span className="block sm:hidden">
                  {showCount && (
                    <span className="text-foreground font-semibold">
                      <Heart className="mr-1 inline size-3.5" aria-hidden />
                      {formatNumber(it.count)}
                      {" · "}
                    </span>
                  )}
                  {/* The day only: the time would be cut off on phones. */}
                  <time dateTime={date.toISOString()}>
                    {DateFormatter.dayMonthYear(date)}
                  </time>
                </span>
                {showCount && sources.length > 0 && (
                  <span className="block truncate">
                    {tr("via")}{" "}
                    {sources
                      .map((s) =>
                        sources.length > 1 || s.count > 1
                          ? `${sourceLabel(s.source)} ×${s.count}`
                          : sourceLabel(s.source),
                      )
                      .join(", ")}
                  </span>
                )}
              </>
            }
            actions={
              <>
                <span className="text-meta text-muted-foreground tabular mr-2 hidden sm:block">
                  {liked}
                </span>
                {showCount && (
                  <span className="figure text-figure mr-1 hidden items-center gap-1 sm:flex">
                    <Heart
                      className="text-muted-foreground size-4"
                      aria-hidden
                    />
                    {formatNumber(it.count)}
                  </span>
                )}
                <PlayButton trackId={it.track_id} name={name} />
                {showCount && (
                  <Button
                    size="icon"
                    variant="ghost"
                    title={tr("undo")}
                    aria-label={tr("undoFor", { name })}
                    disabled={undo.isPending && undo.variables === it.track_id}
                    onClick={() => undo.mutate(it.track_id)}
                  >
                    <Undo2 className="size-4" aria-hidden />
                  </Button>
                )}
              </>
            }
          />
        );
      })}
    </ol>
  );
}
