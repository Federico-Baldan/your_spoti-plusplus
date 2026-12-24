import { useState, type ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  History,
  Minus,
  Trophy,
} from "lucide-react";
import { ApiError } from "@/api/client";
import { api } from "@/api/endpoints";
import type {
  SpotifyTopEntry,
  SpotifyTopKind,
  SpotifyTopRange,
  SpotifyTopSnapshot,
} from "@/api/types";
import { PlayButton, SpotifyCover } from "@/components/Cover";
import { RankRow } from "@/components/RankRow";
import { ArtistLinks } from "@/components/Links";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useApp } from "@/context/app-context";
import { DateFormatter } from "@/lib/date";
import { imageFromUrl } from "@/lib/format";
import {
  changeSummary,
  kindOptions,
  parseKind,
  parseRange,
  parseSnapshot,
  rankChange,
  rankChangeLabel,
  rankChangeText,
  rangeOptions,
  type RankChange,
} from "@/lib/spotify-top";
import { cn } from "@/lib/utils";
import { Segmented } from "@/components/ui/segmented";

const day = (iso: string) => DateFormatter.dayMonthYear(new Date(iso));

export default function SpotifyTop() {
  const { t } = useTranslation("spotifyTop");
  const { guest } = useApp();
  const [params, setParams] = useSearchParams();
  const kind = parseKind(params.get("kind"));
  const range = parseRange(params.get("range"));
  const snapshot = parseSnapshot(params.get("snapshot"));

  const update = (patch: {
    kind?: SpotifyTopKind;
    range?: SpotifyTopRange;
    snapshot?: number | null;
  }) => {
    const next = new URLSearchParams(params);
    if (patch.kind) next.set("kind", patch.kind);
    if (patch.range) next.set("range", patch.range);
    // Another list has other snapshots: kind/range changes go back to the newest.
    if (patch.kind || patch.range || patch.snapshot === null)
      next.delete("snapshot");
    else if (patch.snapshot !== undefined)
      next.set("snapshot", String(patch.snapshot));
    setParams(next, { replace: true });
  };

  const q = useQuery({
    queryKey: ["spotify-top", kind, range, snapshot ?? "latest"],
    queryFn: () => api.spotifyTop(kind, range, snapshot),
    placeholderData: keepPreviousData,
    retry: (count, err) =>
      !(err instanceof ApiError && err.status === 404) && count < 1,
  });
  const data = q.data;
  const current = data?.current ?? null;
  // Snapshots are newest first: the one after the current is the previous one.
  const index =
    current && data ? data.snapshots.findIndex((s) => s.id === current.id) : -1;
  const hasPrevious = index >= 0 && index < (data?.snapshots.length ?? 0) - 1;
  const notFound = q.error instanceof ApiError && q.error.status === 404;

  return (
    <>
      <PageHeader
        title={t("title")}
        subtitle={t("subtitle")}
        showInterval={false}
      />

      <div className="grid gap-8">
        <div className="flex flex-wrap items-center gap-3">
          <Segmented
            label={t("kind.label")}
            value={kind}
            options={kindOptions()}
            onChange={(v) => update({ kind: v })}
          />
          <Segmented
            label={t("range.label")}
            value={range}
            options={rangeOptions()}
            onChange={(v) => update({ range: v })}
          />
        </div>

        {data &&
          data.missingScopes.length > 0 &&
          (guest ? (
            <p className="text-ui text-muted-foreground">
              {t("missingScopeGuest", {
                scopes: data.missingScopes.join(", "),
              })}
            </p>
          ) : (
            <SpotifyReconnect
              missingScopes={data.missingScopes}
              text={t("missingScope")}
            />
          ))}

        {q.isLoading && <LoadingRows rows={8} />}

        {notFound && (
          <Section>
            <EmptyState
              title={t("notFound.title")}
              action={
                <Button
                  variant="outline"
                  onClick={() => update({ snapshot: null })}
                >
                  {t("notFound.showNewest")}
                </Button>
              }
            >
              {t("notFound.text")}
            </EmptyState>
          </Section>
        )}
        {q.error && !notFound && !data && (
          <ErrorState error={q.error} retry={() => void q.refetch()} />
        )}

        {data && !notFound && current === null && (
          <Section>
            <EmptyState
              icon={<History className="size-6" />}
              title={t("noList.title")}
            >
              {t("noList.text")}
            </EmptyState>
          </Section>
        )}

        {data && !notFound && current && (
          <div
            className={cn(
              "grid gap-8 transition-opacity",
              q.isPlaceholderData && "opacity-60",
            )}
          >
            <SnapshotPicker
              snapshots={data.snapshots}
              current={current}
              onPick={(id) =>
                update({ snapshot: id === data.snapshots[0]?.id ? null : id })
              }
            />

            <Section
              title={
                kind === "tracks"
                  ? t("listTitle.tracks")
                  : t("listTitle.artists")
              }
              description={
                <Summary entries={data.entries} hasPrevious={hasPrevious} />
              }
            >
              {data.entries.length === 0 ? (
                <EmptyState title={t("emptyList")} />
              ) : (
                <EntryList
                  entries={data.entries}
                  kind={kind}
                  hasPrevious={hasPrevious}
                />
              )}
            </Section>

            {data.dropped.length > 0 && (
              <Dropped entries={data.dropped} kind={kind} />
            )}
          </div>
        )}
      </div>
    </>
  );
}

function SnapshotPicker({
  snapshots,
  current,
  onPick,
}: {
  snapshots: SpotifyTopSnapshot[];
  current: SpotifyTopSnapshot;
  onPick: (id: number) => void;
}) {
  const { t } = useTranslation("spotifyTop");
  const newest = snapshots[0]?.id === current.id;
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-ui font-semibold" id="snapshot-label">
          {t("snapshot.label")}
        </span>
        <Select
          value={String(current.id)}
          onValueChange={(v) => onPick(Number(v))}
        >
          <SelectTrigger
            className="w-64 max-w-full"
            aria-labelledby="snapshot-label"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            {snapshots.map((s, i) => (
              <SelectItem key={s.id} value={String(s.id)}>
                {day(s.takenAt)}
                {i === 0 ? ` ${t("snapshot.newest")}` : ""}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className="text-meta text-muted-foreground">
          {newest ? t("snapshot.unchangedUntil") : t("snapshot.validUntil")}{" "}
          {DateFormatter.dateTime(new Date(current.lastCheckedAt))}
        </span>
      </div>
      <p className="text-meta text-muted-foreground max-w-[65ch]">
        {t("snapshot.hint")}
        {snapshots.length > 1 &&
          ` ${t("snapshot.saved", { count: snapshots.length })}`}
      </p>
    </div>
  );
}

function Summary({
  entries,
  hasPrevious,
}: {
  entries: SpotifyTopEntry[];
  hasPrevious: boolean;
}) {
  const { t } = useTranslation("spotifyTop");
  if (!hasPrevious) return <>{t("summary.first")}</>;
  const s = changeSummary(entries, true);
  return <>{t("summary.changes", s)}</>;
}

// Arrow and number; the words are there for screen readers.
function ChangeBadge({ change }: { change: RankChange }) {
  const text = rankChangeText(change);
  if (!text) return null;
  const Icon =
    change.type === "up"
      ? ArrowUp
      : change.type === "down"
        ? ArrowDown
        : change.type === "same"
          ? Minus
          : null;
  return (
    <span
      className={cn(
        "tabular text-meta inline-flex min-w-9 items-center gap-0.5 font-semibold",
        change.type === "up" && "text-good",
        change.type === "down" && "text-bad",
        change.type === "new" && "text-ring",
        change.type === "same" && "text-muted-foreground",
      )}
      title={rankChangeLabel(change)}
    >
      {Icon && <Icon className="size-3.5" aria-hidden />}
      {/* the arrow icon replaces the ▲ ▼ = of the text form */}
      <span aria-hidden>
        {change.type === "up" || change.type === "down"
          ? change.by
          : change.type === "new"
            ? text
            : null}
      </span>
      <span className="sr-only">{rankChangeLabel(change)}</span>
    </span>
  );
}

function EntryRow({
  entry,
  kind,
  hasPrevious,
  actions,
  phoneNote,
}: {
  entry: SpotifyTopEntry;
  kind: SpotifyTopKind;
  hasPrevious?: boolean;
  actions?: ReactNode;
  /** A second line on phones, where the right column has no room. */
  phoneNote?: ReactNode;
}) {
  const artists = kind === "artists";
  const item = artists ? "artist" : "track";
  const href = artists
    ? `/artist/${encodeURIComponent(entry.id)}`
    : `/song/${encodeURIComponent(entry.id)}`;
  return (
    <RankRow
      rank={entry.rank}
      cover={
        <>
          {hasPrevious && (
            <span className="w-11 shrink-0">
              <ChangeBadge change={rankChange(entry, true)} />
            </span>
          )}
          <SpotifyCover
            item={item}
            id={entry.id}
            name={entry.name}
            images={imageFromUrl(entry.image)}
            size={40}
            kind={artists ? "artist" : "album"}
          />
        </>
      }
      title={
        <Link to={href} className="hover:underline">
          {entry.name}
        </Link>
      }
      meta={
        <>
          {!artists && entry.artists.length > 0 && (
            <ArtistLinks artists={entry.artists} />
          )}
          {phoneNote && <span className="block sm:hidden">{phoneNote}</span>}
        </>
      }
      actions={
        <>
          {actions}
          <PlayButton trackId={entry.id} name={entry.name} kind={item} />
        </>
      }
    />
  );
}

function EntryList({
  entries,
  kind,
  hasPrevious,
}: {
  entries: SpotifyTopEntry[];
  kind: SpotifyTopKind;
  hasPrevious: boolean;
}) {
  const { t } = useTranslation("spotifyTop");
  return (
    <ol>
      {entries.map((e) => (
        <EntryRow
          key={`${e.rank}-${e.id}`}
          entry={e}
          kind={kind}
          hasPrevious={hasPrevious}
          phoneNote={t("entry.bestRankShort", { rank: e.bestRank })}
          actions={
            <span className="text-meta text-muted-foreground mr-2 hidden shrink-0 text-right sm:block">
              <span className="inline-flex items-center gap-1">
                <Trophy className="size-3.5" aria-hidden />
                {t("entry.bestRank", { rank: e.bestRank })}
              </span>
              <span className="block">
                {t("entry.since", { date: day(e.firstSeenAt) })}
              </span>
            </span>
          }
        />
      ))}
    </ol>
  );
}

function Dropped({
  entries,
  kind,
}: {
  entries: SpotifyTopEntry[];
  kind: SpotifyTopKind;
}) {
  const { t } = useTranslation("spotifyTop");
  const [open, setOpen] = useState(false);
  return (
    <section className="border-rule border-t-2" aria-labelledby="dropped-title">
      <h2>
        <button
          type="button"
          aria-expanded={open}
          aria-controls="dropped-list"
          onClick={() => setOpen((o) => !o)}
          className="hover:bg-accent/50 flex w-full cursor-pointer items-center justify-between gap-3 py-4 text-left -outline-offset-2"
        >
          <span>
            <span
              id="dropped-title"
              className="section-title text-section block"
            >
              {t("dropped.title", { n: entries.length })}
            </span>
            <span className="text-meta text-muted-foreground block">
              {t("dropped.description")}
            </span>
          </span>
          <ChevronDown
            className={cn(
              "size-5 shrink-0 transition-transform",
              open && "rotate-180",
            )}
            aria-hidden
          />
        </button>
      </h2>
      {open && (
        <ol id="dropped-list">
          {entries.map((e) => (
            <EntryRow
              key={`${e.rank}-${e.id}`}
              entry={e}
              kind={kind}
              actions={
                <span className="text-meta text-muted-foreground mr-2 hidden shrink-0 text-right sm:block">
                  {t("entry.bestRank", { rank: e.bestRank })} ·{" "}
                  {t("entry.since", { date: day(e.firstSeenAt) })}
                </span>
              }
            />
          ))}
        </ol>
      )}
    </section>
  );
}
