import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams } from "react-router";
import {
  Archive,
  ArrowRightLeft,
  Check,
  CopyX,
  RefreshCw,
  Trash2,
  X,
} from "lucide-react";
import { toast } from "sonner";
import { api } from "@/api/endpoints";
import type {
  CleanupEntry,
  CleanupTracksResponse,
  PlaylistRef,
} from "@/api/types";
import { ArchiveDialog } from "@/components/cleanup/ArchiveDialog";
import { CleanupTable } from "@/components/cleanup/CleanupTable";
import { FilterPanel } from "@/components/cleanup/FilterPanel";
import { RecentActions } from "@/components/cleanup/RecentActions";
import { Cover } from "@/components/Cover";
import { PageHeader } from "@/components/PageHeader";
import { Section } from "@/components/Section";
import { SpotifyReconnect } from "@/components/SpotifyReconnect";
import { Kpi, KpiRow } from "@/components/Kpi";
import { EmptyState, ErrorState, LoadingRows } from "@/components/States";
import { useTrackSelection } from "@/components/TrackSelection";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Segmented } from "@/components/ui/segmented";
import { ConfirmDialog } from "@/pages/settings/parts";
import { toastActionError } from "@/lib/action-errors";
import { needsSpotifyReconnect } from "@/lib/auth";
import {
  DEFAULT_FILTERS,
  countLikedElsewhere,
  keptSongs,
  likedElsewhereHint,
  archiveBody,
  duplicateIds,
  evaluateTracks,
  formatBytes,
  rowKeys,
  selectedEntries,
  saveArchiveChoice,
  skipDataState,
  sortTracks,
  summarize,
  withoutEntries,
  type CleanupFilters,
  type SortDir,
  type SortKey,
  type StoredArchive,
} from "@/lib/cleanup";
import { DateFormatter } from "@/lib/date";
import { formatDuration, formatNumber, imageFromUrl } from "@/lib/format";
import { playlistName } from "@/lib/backups";

const LIKED = "liked";

export default function Cleanup() {
  const { t } = useTranslation("cleanup");
  const { sourceId = LIKED } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const sources = useQuery({
    queryKey: ["cleanup-sources"],
    queryFn: api.cleanupSources,
    staleTime: 5 * 60_000,
  });
  const tracks = useQuery({
    queryKey: ["cleanup-tracks", sourceId],
    queryFn: () => api.cleanupTracks(sourceId),
    // Loading a big source takes seconds and saves a backup on the server: no automatic refetch.
    staleTime: 10 * 60_000,
    refetchOnWindowFocus: false,
    retry: (count, err) => !needsSpotifyReconnect(err) && count < 1,
  });

  const [filters, setFilters] = useState<CleanupFilters>(DEFAULT_FILTERS);
  const [view, setView] = useState<"matches" | "all">("matches");
  const [sort, setSort] = useState<{ key: SortKey; dir: SortDir }>({
    key: "position",
    dir: "asc",
  });
  // A removal dialog keeps the rows it was opened for: a reload that arrives
  // under it must not change what gets removed.
  const [dialog, setDialog] = useState<
    | { kind: "archive" | "remove"; entries: CleanupEntry[]; elsewhere: number }
    | { kind: "dedupe" }
    | null
  >(null);
  // "now" fixed per loaded data, so filters do not change while the page is open.
  const now = useMemo(
    () => new Date(tracks.dataUpdatedAt),
    [tracks.dataUpdatedAt],
  );

  const data = tracks.data;
  const source: PlaylistRef | undefined =
    data?.source ?? sources.data?.find((s) => s.id === sourceId);
  const allowDuplicates = data ? !data.source.isLiked : false;
  const evaluated = useMemo(
    () =>
      data
        ? evaluateTracks(
            data.tracks,
            filters,
            now,
            allowDuplicates,
            data.country,
          )
        : [],
    [data, filters, now, allowDuplicates],
  );
  const summary = useMemo(() => summarize(evaluated), [evaluated]);
  const rows = useMemo(
    () =>
      sortTracks(
        view === "matches" ? evaluated.filter((r) => r.match) : evaluated,
        sort.key,
        sort.dir,
      ),
    [evaluated, view, sort],
  );
  const dupIds = useMemo(
    () => (data && allowDuplicates ? duplicateIds(data.tracks) : []),
    [data, allowDuplicates],
  );
  const dupRows = data
    ? data.tracks.filter((t) => t.duplicateOf !== null).length
    : 0;

  const keys = useMemo(() => rowKeys(data?.tracks ?? []), [data]);
  const resetKey = `${sourceId}|${view}|${sort.key}|${sort.dir}|${JSON.stringify(filters)}`;
  const selection = useTrackSelection(
    rows.map((r) => r.item.track.id),
    resetKey,
    { toggle: true, rowKeys: rows.map((r) => keys.get(r.item.position)!) },
  );
  // By row, not by song: a song can be in a playlist several times.
  const picked = selection.selected.flatMap((i) => rows[i] ?? []);
  const count = picked.length;
  const elsewhereSelected = countLikedElsewhere(picked);
  const openDialog = (kind: "archive" | "remove") =>
    data &&
    setDialog({
      kind,
      entries: selectedEntries(
        data.tracks,
        picked.map((r) => r.item),
      ),
      elsewhere: elsewhereSelected,
    });
  const matchIndices = rows.flatMap((r, i) => (r.match ? [i] : []));
  const skipState = data ? skipDataState(data.skipTrackerSince, now) : "ok";

  const invalidateAfterChange = () => {
    void queryClient.invalidateQueries({ queryKey: ["cleanup-tracks"] });
    void queryClient.invalidateQueries({ queryKey: ["cleanup-actions"] });
    void queryClient.invalidateQueries({ queryKey: ["cleanup-sources"] });
    void queryClient.invalidateQueries({ queryKey: ["playlists"] });
    void queryClient.invalidateQueries({ queryKey: ["backups"] });
  };

  const undo = async (actionId: number) => {
    try {
      const res = await api.cleanupUndo(actionId);
      toast.success(t("page.toast.restored", { count: res.restored }));
      invalidateAfterChange();
    } catch (err) {
      toastActionError(err, t("page.toast.undoError"));
      void queryClient.invalidateQueries({ queryKey: ["cleanup-actions"] });
    }
  };

  const apply = async (
    entries: CleanupEntry[],
    choice: StoredArchive | null,
  ) => {
    if (!data) return;
    try {
      const res = await api.cleanupApply(
        data.source.id,
        entries,
        choice ? archiveBody(choice) : null,
      );
      if (choice) {
        saveArchiveChoice(
          data.source.id,
          res.archive
            ? { playlistId: res.archive.id, name: res.archive.name }
            : choice,
        );
      }
      // Show the result at once; the reload from Spotify follows in the background.
      queryClient.setQueryData<CleanupTracksResponse>(
        ["cleanup-tracks", sourceId],
        (old) =>
          old
            ? {
                ...old,
                tracks: withoutEntries(old.tracks, entries),
              }
            : old,
      );
      selection.clear();
      toast.success(
        t("page.toast.removed", {
          count: res.removed,
          source: playlistName(data.source),
        }),
        {
          description: res.archive
            ? t("page.toast.archivedIn", {
                archived: res.archived,
                archive: res.archive.name,
              })
            : t("page.toast.removedNoArchive"),
          duration: 15000,
          action: {
            label: t("common:actions.undo"),
            onClick: () => void undo(res.actionId),
          },
        },
      );
      invalidateAfterChange();
    } catch (err) {
      toastActionError(err, t("page.toast.moveError"));
      invalidateAfterChange();
      throw err;
    }
  };

  const dedupe = async () => {
    if (!data) return;
    try {
      const res = await api.cleanupDedupe(data.source.id, dupIds);
      toast.success(t("page.toast.deduped", { count: res.fixed }));
      invalidateAfterChange();
    } catch (err) {
      toastActionError(err, t("page.toast.dedupeError"));
      invalidateAfterChange();
    }
  };

  const reconnect =
    needsSpotifyReconnect(tracks.error) || needsSpotifyReconnect(sources.error);

  return (
    <>
      <PageHeader
        title={t("page.title")}
        subtitle={t("page.subtitle")}
        showInterval={false}
        actions={
          <div className="flex w-full items-center gap-2 sm:w-auto">
            <SourcePicker
              value={sourceId}
              current={source}
              sources={sources.data}
              loading={sources.isLoading}
              onChange={(id) =>
                navigate(
                  id === LIKED
                    ? "/cleanup"
                    : `/cleanup/${encodeURIComponent(id)}`,
                )
              }
            />
            <Button
              variant="outline"
              size="icon"
              onClick={() => void tracks.refetch()}
              disabled={tracks.isFetching}
              aria-label={t("page.reload")}
              title={t("page.reload")}
            >
              <RefreshCw
                className={tracks.isFetching ? "size-4 animate-spin" : "size-4"}
                aria-hidden
              />
            </Button>
          </div>
        }
      />

      <div className="grid gap-12">
        {reconnect && (
          <SpotifyReconnect error={tracks.error ?? sources.error} />
        )}
        {sources.error && !reconnect && (
          <ErrorState
            error={sources.error}
            retry={() => void sources.refetch()}
          />
        )}

        {tracks.isLoading && (
          <LoadingPanel name={source && playlistName(source)} />
        )}
        {tracks.error && !data && !reconnect && (
          <Section>
            <ErrorState
              error={tracks.error}
              retry={() => void tracks.refetch()}
            />
          </Section>
        )}

        {data && (
          <>
            <FilterPanel
              filters={filters}
              onChange={setFilters}
              allowDuplicates={allowDuplicates}
              duplicateCount={dupRows}
              country={data?.country}
              unavailableCount={
                data ? data.tracks.filter((t) => !t.playable).length : 0
              }
            />

            {filters.skipped && skipState !== "ok" && (
              <p className="text-ui border-input rounded-md border px-3 py-2">
                {skipState === "none"
                  ? t("page.skipDataNone")
                  : t("page.skipDataRecent", {
                      date: DateFormatter.longDate(
                        new Date(data.skipTrackerSince!),
                      ),
                    })}
              </p>
            )}

            <section aria-label={t("page.summary")}>
              <KpiRow count={4}>
                <Kpi
                  label={t("page.stats.source")}
                  value={formatNumber(summary.total)}
                  note={formatDuration(summary.durationBefore)}
                />
                <Kpi
                  label={t("page.stats.matches")}
                  value={formatNumber(summary.matches)}
                  note={
                    summary.total > 0
                      ? t("page.stats.matchesShare", {
                          percent: Math.round(
                            (summary.matches / summary.total) * 100,
                          ),
                        })
                      : undefined
                  }
                />
                <Kpi
                  label={t("page.stats.before")}
                  value={
                    <span className="whitespace-nowrap max-sm:text-figure">
                      {t("page.stats.about", {
                        size: formatBytes(summary.bytesBefore),
                      })}
                    </span>
                  }
                  note={formatDuration(summary.durationBefore)}
                />
                <Kpi
                  label={t("page.stats.after")}
                  value={
                    <span className="whitespace-nowrap max-sm:text-figure">
                      {t("page.stats.about", {
                        size: formatBytes(summary.bytesAfter),
                      })}
                    </span>
                  }
                  note={t("page.stats.afterSecondary", {
                    duration: formatDuration(summary.durationAfter),
                    size: formatBytes(summary.bytesBefore - summary.bytesAfter),
                  })}
                />
              </KpiRow>
              <p className="text-meta text-muted-foreground mt-2">
                {t("page.sizeNote")}
              </p>
            </section>

            {allowDuplicates && dupIds.length > 0 && (
              <div className="text-ui flex flex-wrap items-center gap-x-4 gap-y-2 border-y py-3">
                <CopyX className="size-5 shrink-0" aria-hidden />
                <p className="min-w-0 flex-1 basis-64">
                  {t("page.duplicates.banner", {
                    songs: t("page.duplicates.songs", {
                      count: dupIds.length,
                    }),
                    entries: t("page.duplicates.entries", { count: dupRows }),
                  })}
                </p>
                <Button
                  variant="outline"
                  onClick={() => setDialog({ kind: "dedupe" })}
                >
                  {t("page.dedupeButton")}
                </Button>
              </div>
            )}

            <Section
              title={
                view === "matches" ? t("page.matches") : t("page.allSongs")
              }
              description={t("page.selectionHint")}
            >
              <div className="flex flex-wrap items-center gap-2 pb-3">
                <Segmented
                  label={t("page.view")}
                  value={view}
                  onChange={setView}
                  options={[
                    {
                      value: "matches",
                      label: t("page.viewMatches", {
                        n: formatNumber(summary.matches),
                      }),
                    },
                    {
                      value: "all",
                      label: t("page.viewAll", {
                        n: formatNumber(summary.total),
                      }),
                    },
                  ]}
                />
                <Button
                  variant="outline"
                  disabled={matchIndices.length === 0}
                  onClick={() => selection.selectIndices(matchIndices)}
                >
                  {t("page.allMatches")}
                </Button>
              </div>
              {rows.length === 0 ? (
                <EmptyState
                  title={
                    view === "matches"
                      ? t("page.empty.matchesTitle")
                      : t("page.empty.sourceTitle")
                  }
                >
                  {view === "matches"
                    ? t("page.empty.matches")
                    : t("page.empty.source")}
                </EmptyState>
              ) : (
                <CleanupTable
                  key={resetKey}
                  rows={rows}
                  sort={sort}
                  onSort={setSort}
                  selection={selection}
                  skipOnlySource={filters.skipOnlySource}
                  skipIncludeHistory={filters.skipIncludeHistory}
                  contextSince={data.contextSince}
                />
              )}
              {count > 0 && (
                <div className="sticky bottom-[calc(4.25rem+env(safe-area-inset-bottom))] z-20 mt-4 flex justify-center lg:bottom-4">
                  <div
                    role="status"
                    className="bg-popover text-popover-foreground border-input shadow-overlay text-ui flex flex-wrap items-center justify-center gap-2 rounded-xl border py-1.5 pr-1.5 pl-4"
                  >
                    <span className="tabular font-semibold whitespace-nowrap max-sm:sr-only">
                      {t("page.selected", { count })}
                    </span>
                    {/* Phones: numbers alone keep the bar in one row. */}
                    <span
                      className="tabular flex items-center gap-1 font-semibold sm:hidden"
                      aria-hidden
                    >
                      <Check className="size-4" />
                      {count}
                    </span>
                    {elsewhereSelected > 0 && (
                      <span
                        className="text-meta text-muted-foreground inline-flex items-center gap-1"
                        title={likedElsewhereHint()}
                      >
                        <ArrowRightLeft className="size-3.5" aria-hidden />
                        <span className="max-sm:sr-only">
                          {t("page.elsewhereSelected", {
                            n: elsewhereSelected,
                          })}
                        </span>
                        <span className="tabular sm:hidden" aria-hidden>
                          {elsewhereSelected}
                        </span>
                      </span>
                    )}
                    <Button
                      className="max-sm:size-11 max-sm:px-0"
                      onClick={() => openDialog("archive")}
                      aria-label={t("page.archiveButton")}
                    >
                      <Archive className="size-4" aria-hidden />
                      <span className="max-sm:hidden">
                        {t("page.archiveButton")}
                      </span>
                    </Button>
                    <Button
                      variant="destructive"
                      className="max-sm:size-11 max-sm:px-0"
                      onClick={() => openDialog("remove")}
                      aria-label={t("page.removeOnly")}
                    >
                      <Trash2 className="size-4" aria-hidden />
                      <span className="max-sm:hidden">
                        {t("page.removeOnly")}
                      </span>
                    </Button>
                    <Button
                      size="icon"
                      variant="ghost"
                      onClick={selection.clear}
                      aria-label={t("page.clearSelection")}
                    >
                      <X className="size-4" aria-hidden />
                    </Button>
                  </div>
                </div>
              )}
            </Section>
          </>
        )}

        <RecentActions onUndo={undo} />
      </div>

      {data && dialog?.kind === "archive" && (
        <ArchiveDialog
          source={data.source}
          count={dialog.entries.length}
          kept={keptSongs(dialog.entries)}
          likedElsewhere={dialog.elsewhere}
          onClose={() => setDialog(null)}
          onMove={(choice) => apply(dialog.entries, choice)}
          onRemoveOnly={() => setDialog({ ...dialog, kind: "remove" })}
        />
      )}
      {data && dialog?.kind === "remove" && (
        <ConfirmDialog
          open
          destructive
          title={t("page.removeDialog.title", { count: dialog.entries.length })}
          description={[
            t("page.removeDialog.description", {
              source: playlistName(data.source),
            }),
            keptSongs(dialog.entries) > 0 &&
              t("page.keptCopies", { count: keptSongs(dialog.entries) }),
            dialog.elsewhere > 0 &&
              t("page.removeDialog.elsewhere", { n: dialog.elsewhere }),
          ]
            .filter(Boolean)
            .join(" ")}
          confirmLabel={t("page.removeDialog.confirm")}
          onConfirm={() => apply(dialog.entries, null).catch(() => undefined)}
          onClose={() => setDialog(null)}
        />
      )}
      {data && (
        <ConfirmDialog
          open={dialog?.kind === "dedupe"}
          title={t("page.dedupeDialog.title")}
          description={t("page.dedupeDialog.description", {
            count: dupRows,
            source: playlistName(data.source),
          })}
          confirmLabel={t("page.dedupeDialog.confirm")}
          onConfirm={dedupe}
          onClose={() => setDialog(null)}
        />
      )}
    </>
  );
}

function SourcePicker({
  value,
  current,
  sources,
  loading,
  onChange,
}: {
  value: string;
  current: PlaylistRef | undefined;
  sources: PlaylistRef[] | undefined;
  loading: boolean;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation("cleanup");
  // While the list loads, show the current source as the only entry.
  const items = sources ?? (current ? [current] : []);
  return (
    <Select
      value={value}
      onValueChange={onChange}
      disabled={loading && !current}
    >
      <SelectTrigger
        className="w-full sm:w-72"
        aria-label={t("page.pickSource")}
      >
        <SelectValue
          placeholder={
            loading ? t("page.loadingSources") : t("page.pickSource")
          }
        />
      </SelectTrigger>
      <SelectContent position="popper" className="max-h-80">
        {items.map((s) => (
          <SelectItem key={s.id} value={s.id}>
            <span className="flex min-w-0 items-center gap-2">
              <Cover images={imageFromUrl(s.image)} size={24} />
              <span className="truncate">{playlistName(s)}</span>
              {s.trackCount > 0 && (
                <span className="text-meta text-muted-foreground tabular">
                  {formatNumber(s.trackCount)}
                </span>
              )}
            </span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function LoadingPanel({ name }: { name?: string }) {
  const { t } = useTranslation("cleanup");
  return (
    <Section>
      <p className="text-ui text-muted-foreground mb-3" aria-hidden>
        {name ? t("page.loadingNamed", { name }) : t("page.loading")}
      </p>
      <LoadingRows
        rows={8}
        label={name ? t("page.loadingNamed", { name }) : t("page.loading")}
      />
    </Section>
  );
}
